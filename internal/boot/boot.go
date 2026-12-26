// Package boot 把「打开项目 → 数据库 → 源 → API → 下载器 → HTTP 监听」
// 抽成可复用启动器，CLI（cmd/reelkeep）与桌面壳（desktop）共用。
package boot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/api"
	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/builtinsources"
	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/download"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/proc"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
	autosource "github.com/OOPQ/reelkeep/internal/source/auto"
	websource "github.com/OOPQ/reelkeep/internal/source/web"
	ytsource "github.com/OOPQ/reelkeep/internal/source/ytdlp"
	"github.com/OOPQ/reelkeep/internal/store"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
	"github.com/OOPQ/reelkeep/web"
)

// Options 是启动参数。
type Options struct {
	Paths     config.Paths
	Port      int
	Version   string
	NoBrowser bool
	Logf      func(format string, args ...any)
}

// Instance 是启动后的运行实例。
type Instance struct {
	URL      string
	Port     int
	Paths    config.Paths
	Store    *store.Store
	Server   *api.Server
	Download *download.Manager
	Source   *rule.Manager
	Existing bool

	http  *http.Server
	extra []*http.Server
	ln    net.Listener
	lock  *proc.FileLock
}

// ResolveProject 决定项目目录并初始化结构（与 CLI 行为一致）。
func ResolveProject(flag string) (config.Paths, error) {
	root, err := config.Resolve(flag)
	if err != nil {
		return config.Paths{}, err
	}
	paths := config.ForRoot(root)
	if err := paths.Ensure(); err != nil {
		return paths, fmt.Errorf("初始化项目失败: %w", err)
	}
	_ = config.SaveProject(root)
	return paths, nil
}

// Start 启动服务；已有实例在跑时返回 Existing=true 的实例。
func Start(ctx context.Context, opt Options) (*Instance, error) {
	logf := opt.Logf
	if logf == nil {
		logf = log.Printf
	}
	paths := opt.Paths
	warnSyncDir(paths.Root)

	port := opt.Port
	if port <= 0 {
		port = 8791
	}
	// 同一项目可能已经在相邻端口跑着（项目切换/多窗口），先扫描并复用。
	if existing, ok := findExisting(paths.Root, port); ok {
		return &Instance{
			URL: fmt.Sprintf("http://127.0.0.1:%d/", existing), Port: existing,
			Paths: paths, Existing: true,
		}, nil
	}

	// 用项目内的锁文件兜住「同时双击两次」的竞态：抢不到锁说明另一个进程正在启动。
	lockPath := filepath.Join(paths.DataDir, "instance.lock")
	portFile := filepath.Join(paths.DataDir, "instance.port")
	lock, err := proc.LockFile(lockPath)
	if errors.Is(err, proc.ErrLocked) {
		for i := 0; i < 25; i++ {
			if p := lockPort(portFile); p > 0 {
				if _, ok := probe(p); ok {
					return &Instance{
						URL: fmt.Sprintf("http://127.0.0.1:%d/", p), Port: p,
						Paths: paths, Existing: true,
					}, nil
				}
			} else if existing, ok := findExisting(paths.Root, port); ok {
				return &Instance{
					URL: fmt.Sprintf("http://127.0.0.1:%d/", existing), Port: existing,
					Paths: paths, Existing: true,
				}, nil
			}
			time.Sleep(120 * time.Millisecond)
		}
		return nil, fmt.Errorf("项目已在另一个进程里打开，但没有响应；请稍后重试或关闭多余窗口")
	}
	if err != nil {
		return nil, fmt.Errorf("创建实例锁失败: %w", err)
	}
	releaseLock := true
	defer func() {
		if releaseLock {
			lock.Release()
		}
	}()

	if _, pending := backup.PendingRestore(paths); pending {
		// 数据库备份可能早于文件布局迁移或下载：恢复前先把当前 UID→实际文件位置
		// 存下来，恢复后由 Server.Boot 按 UID 重新关联，绝不拿旧路径删文件。
		if current, err := store.Open(paths.Database); err != nil {
			logf("恢复备份前读取当前媒体位置失败: %v", err)
		} else {
			if rows, err := current.LoadRows(); err != nil {
				logf("恢复备份前读取台账失败: %v", err)
			} else if err := backup.SaveMediaLocations(paths, backup.LocationsFromRows(rows)); err != nil {
				logf("保存媒体位置对照表失败: %v", err)
			}
			_ = current.Close()
		}
	}
	if p, err := backup.ApplyPending(paths); err != nil {
		logf("恢复数据库备份失败: %v", err)
	} else if p.Name != "" {
		logf("已恢复数据库备份: %s", p.Name)
	}

	st, err := store.Open(paths.Database)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	cleanup := func() { _ = st.Close() }
	if n, err := st.ResetQueuedLinkCandidates(); err != nil {
		logf("恢复收件箱候选状态失败: %v", err)
	} else if n > 0 {
		logf("已恢复 %d 条中断的收件箱候选", n)
	}
	if n, err := st.PruneAddedLinkCandidates(time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")); err != nil {
		logf("清理已入库候选失败: %v", err)
	} else if n > 0 {
		logf("已清理 %d 条 30 天前的已入库候选", n)
	}
	if info, made, err := backup.Auto(paths, st); err != nil {
		logf("自动备份数据库失败: %v", err)
	} else if made {
		logf("已创建数据库备份: %s", info.Name)
	}

	settings := config.LoadSettings(paths)
	proxyCfg := netproxy.NewConfig(settings.ProxyMode, settings.Proxy)
	if strings.TrimSpace(settings.FFmpegPath) == "" {
		if ff := proc.FindFFmpeg(""); ff != "" {
			settings.FFmpegPath = ff
			_ = config.SaveSettings(paths, settings)
			logf("自动检测到 ffmpeg: %s", ff)
		}
	}
	ytClient := ytdlp.New(settings.YtDlpPath)
	ytClient.SetProxyConfig(proxyCfg)
	ytClient.SetCookies(settings.YtDlpCookies)
	ytClient.SetJSRuntime(settings.YtDlpJSRuntime)
	ytClient.SetImpersonate(settings.YtDlpImpersonate)
	ytClient.SetCookiesFromBrowser(settings.YtDlpCookiesFromBrowser)
	if strings.TrimSpace(settings.YtDlpPath) == "" && ytClient.Available() {
		settings.YtDlpPath = ytClient.Path()
		_ = config.SaveSettings(paths, settings)
		logf("自动检测到 yt-dlp: %s", settings.YtDlpPath)
	}
	reg, err := source.NewRegistry(source.DefaultConfigPath())
	if err != nil {
		logf("源清单加载失败（抓取不可用）: %v", err)
		reg = source.EmptyRegistry()
	}
	// 通用「链接抓取」源（原生实现）：other 先试 yt-dlp，再回退网页解析。
	reg.Register("web", websource.New)
	ytAdapter := ytsource.New(ytClient)
	reg.Register("ytdlp", func() source.Source { return ytAdapter })
	reg.Register("other", func() source.Source { return autosource.New(ytAdapter) })
	// 配置里声明 listUrl 的源直接注册成 v2 列表源，不需要写 Go 代码。
	for _, m := range reg.Enabled() {
		if strings.TrimSpace(m.ListURL) == "" {
			continue
		}
		m := m
		reg.RegisterList(m.Key, func() source.ListSource {
			return ytsource.NewList(ytClient, m.Key, m.Name, m.ListURL, m.Provider, m.ListLimit)
		})
	}
	websource.Configure(proxyCfg)
	autosource.ConfigureHandoff(settings.YtdlpHandoffEnabled())
	mgr := rule.NewManager(config.SourceStatePath(), reg)
	if err := mgr.SetBuiltins(builtinsources.Packages()); err != nil {
		cleanup()
		return nil, fmt.Errorf("加载内置解析器失败: %w", err)
	}
	mgr.SetProxy(proxyCfg)
	loadErrs := mgr.LoadAll()
	// qise-video 已合并进 qise：旧 token/下载任务/刷新仍按源 id 查找到合并后的解析器。
	reg.RegisterAlias("qise-video", "qise")

	assets, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("前端资源缺失: %w", err)
	}
	dl := download.NewManager(paths, st, reg, mgr.Cookie, nil, nil,
		func(kind, msg string) { logf("[%s] %s", kind, msg) })
	dl.SetSettings(download.Settings{
		Concurrent: settings.Concurrent, FFmpeg: settings.FFmpegPath, YtDlp: settings.YtDlpPath,
		YtDlpCookies: settings.YtDlpCookies, YtDlpJSRuntime: settings.YtDlpJSRuntime,
		YtDlpImpersonate: settings.YtDlpImpersonate, YtDlpCookiesFromBrowser: settings.YtDlpCookiesFromBrowser,
		Proxy:      proxyCfg,
		RetryCount: settings.RetryCount, RetryDelay: time.Duration(settings.RetryDelay) * time.Second,
		TorrentLimitKB:      settings.TorrentLimitKB,
		HTTPLimitKB:         settings.HTTPLimitKB,
		HTTPConnections:     settings.HTTPConnections,
		PerSourceConcurrent: settings.PerSourceConcurrent,
		TorrentBackend:      settings.TorrentBackend,
		QbtURL:              settings.QbtURL, QbtUser: settings.QbtUser, QbtPass: settings.QbtPass,
	})

	rankSvc := rankpkg.New(st)
	rankSvc.Register("bilibili", rankpkg.NewBilibiliFetcher())
	rankSvc.Register("ytdlp", rankpkg.NewYtDlpFetcher(ytClient))
	rankSvc.Register("native", &rankpkg.ListSourceFetcher{Reg: reg})
	rankSvc.Register("rule", &rankpkg.ListSourceFetcher{Reg: reg})
	// 内置解析器的列表源统一生成榜单。
	if err := rankSvc.SyncListSources(reg.ListSources()); err != nil {
		logf("同步内置源榜单失败: %v", err)
	}
	if n, err := rankSvc.DisableMissingSourceCharts(builtinsources.IDs()); err != nil {
		logf("停用失效源榜单失败: %v", err)
	} else if n > 0 {
		logf("已停用 %d 个引用已移除外部源的榜单", n)
	}
	if err := rankSvc.EnsureCharts(rankpkg.BilibiliCharts()); err != nil {
		cleanup()
		return nil, fmt.Errorf("初始化榜单失败: %w", err)
	}
	if n, err := rankSvc.PruneSnapshots(); err != nil {
		logf("快照保留清理失败: %v", err)
	} else if n > 0 {
		logf("已清理旧榜单快照 %d 条", n)
	}

	srv := api.New(paths, st, reg, mgr, dl, settings, assets)
	srv.SetLogFile(filepath.Join(paths.Logs, "app.jsonl"))
	srv.SetYtDlp(ytClient)
	srv.SetRank(rankSvc)
	srv.SetVersion(opt.Version)
	if err := srv.Boot(); err != nil {
		cleanup()
		return nil, fmt.Errorf("启动失败: %w", err)
	}
	srv.StartCoverWorker(ctx)
	srv.StartPreviewWorker(ctx)
	dl.SetOnRow(srv.ReloadRow)

	ln, actualPort, err := listen(port)
	if err != nil {
		cleanup()
		return nil, err
	}
	// 记下端口，后启动的实例能直接找到它，不再依赖端口窗口扫描。
	_ = os.WriteFile(portFile, []byte(strconv.Itoa(actualPort)), 0o644)
	srv.SetPort(actualPort)

	mediaPort, coverPort := actualPort, actualPort
	var extra []*http.Server
	if mediaLn, p, err := listen(actualPort + 1); err != nil {
		logf("媒体独立端口启动失败，回退主端口: %v", err)
	} else {
		mediaPort = p
		mediaSrv := &http.Server{
			Handler:           srv.MediaHandler(),
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		extra = append(extra, mediaSrv)
		go func() {
			if err := mediaSrv.Serve(mediaLn); err != nil && err != http.ErrServerClosed {
				logf("媒体 HTTP 服务退出: %v", err)
			}
		}()
	}
	if coverLn, p, err := listen(mediaPort + 1); err != nil {
		logf("封面独立端口启动失败，回退媒体端口: %v", err)
	} else {
		coverPort = p
		coverSrv := &http.Server{
			Handler:           srv.CoverHandler(),
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		extra = append(extra, coverSrv)
		go func() {
			if err := coverSrv.Serve(coverLn); err != nil && err != http.ErrServerClosed {
				logf("封面 HTTP 服务退出: %v", err)
			}
		}()
	}
	srv.SetAssetPorts(mediaPort, coverPort)

	if err := dl.Start(context.Background()); err != nil {
		logf("下载器启动失败: %v", err)
	}

	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			logf("HTTP 服务退出: %v", err)
		}
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", actualPort)
	inst := &Instance{
		URL: url, Port: actualPort, Paths: paths, Store: st, Server: srv,
		Download: dl, Source: mgr, http: httpSrv, extra: extra, ln: ln, lock: lock,
	}
	releaseLock = false
	if loaded := mgr.List(); len(loaded) > 0 {
		srv.LogBuffer().Add("source", fmt.Sprintf("已加载 %d 个内置解析器", len(loaded)))
	}
	for _, e := range loadErrs {
		logf("内置解析器加载失败: %v", e)
		srv.LogBuffer().Add("source", "内置解析器加载失败: "+e.Error())
	}
	srv.LogBuffer().Add("boot", fmt.Sprintf("服务启动 %s（%s）", url, opt.Version))
	if !opt.NoBrowser {
		OpenBrowser(url)
	}
	return inst, nil
}

// Close 停止 HTTP、下载器与数据库。
func (i *Instance) Close() {
	if i == nil || i.Existing {
		return
	}
	if i.Server != nil {
		i.Server.StopCoverWorker()
		i.Server.StopPreviewWorker()
	}
	if i.http != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = i.http.Shutdown(ctx)
		cancel()
	}
	for _, srv := range i.extra {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	if i.Download != nil {
		i.Download.Stop()
	}
	if i.Store != nil {
		_ = i.Store.Close()
	}
	if i.lock != nil {
		_ = os.Remove(filepath.Join(i.Paths.DataDir, "instance.port"))
		i.lock.Release()
	}
}

// SetupLog 写 项目\data\logs\console.log，超过 5MB 轮转。
func SetupLog(paths config.Paths) (*log.Logger, func()) {
	if err := os.MkdirAll(paths.Logs, 0o755); err != nil {
		return log.New(os.Stderr, "", log.LstdFlags), func() {}
	}
	p := filepath.Join(paths.Logs, "console.log")
	if info, err := os.Stat(p); err == nil && info.Size() > 5<<20 {
		_ = os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return log.New(os.Stderr, "", log.LstdFlags), func() {}
	}
	return log.New(io.MultiWriter(os.Stderr, f), "", log.LstdFlags), func() { _ = f.Close() }
}

// ---------- 内部工具 ----------

func warnSyncDir(root string) {
	lower := strings.ToLower(root)
	for _, bad := range []string{"onedrive", "dropbox", "google drive", "坚果云", "nutstore", "baidunetdisk", "\\\\"} {
		if strings.Contains(lower, bad) {
			fmt.Fprintln(os.Stderr, "警告: 项目目录看起来在同步盘/网络盘上，SQLite WAL 可能损坏；建议换到本地磁盘。")
			return
		}
	}
}

// lockPort 读锁文件里记录的端口（未写入时返回 0）。
func lockPort(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 || n > 65535 {
		return 0
	}
	return n
}

// findExisting 在 base..base+20 里找同一项目的实例。
func findExisting(root string, base int) (int, bool) {
	for p := base; p < base+20; p++ {
		got, ok := probe(p)
		if ok && samePath(got, root) {
			return p, true
		}
	}
	return 0, false
}

// probe 判断端口上跑的是不是本程序，并返回它的项目根目录（用轻量的 /api/health）。
func probe(port int) (string, bool) {
	cli := http.Client{Timeout: 800 * time.Millisecond}
	resp, err := cli.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var p struct {
		OK      bool   `json:"ok"`
		Project string `json:"project"`
	}
	if json.NewDecoder(resp.Body).Decode(&p) != nil {
		return "", false
	}
	if !p.OK || p.Project == "" {
		return "", false
	}
	return p.Project, true
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func listen(port int) (net.Listener, int, error) {
	for p := port; p < port+20; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, p, nil
		}
		fmt.Printf("端口 %d 不可用，尝试下一个…\n", p)
	}
	// Windows 上 Hyper-V/WSL/Docker 可能整段保留端口；兜底让系统分配一个空闲端口，
	// 后续启动会通过项目锁文件里的 instance.port 找到这个实例。
	if ln, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		return ln, ln.Addr().(*net.TCPAddr).Port, nil
	}
	return nil, 0, fmt.Errorf("%d-%d 全部端口被占用", port, port+19)
}

// OpenBrowser 用系统默认浏览器打开地址。
func OpenBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "打开浏览器失败:", err)
	}
}
