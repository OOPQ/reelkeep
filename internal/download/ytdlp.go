package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	goytdlp "github.com/lrstanley/go-ytdlp"

	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

// runYtDlp 用 yt-dlp 下载需要合并音视频/字幕的站点，再移动进媒体目录。
//
// 参数、进度回调都走 go-ytdlp，避免再手写 --progress-template 和逐行解析。
func (m *Manager) runYtDlp(ctx context.Context, t *Task) error {
	settings := m.getSettings()
	bin := strings.TrimSpace(settings.YtDlp)
	if bin == "" {
		bin = ytdlp.Find("")
	}
	if bin == "" {
		return errors.New("yt-dlp 未安装：请先在设置里填写路径或自动下载")
	}
	page := strings.TrimSpace(t.M.URL)
	if _, err := ytdlp.ValidateURL(page); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(m.paths.DataDir, "ytdlp-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	quality := strings.TrimSpace(t.M.Quality)
	if quality == "" {
		quality = settings.YtDlpQuality
	}
	// 先解析再下载；把阶段暴露给队列，避免长时间看起来“没反应”。
	m.mu.Lock()
	t.phase = "extracting"
	m.mu.Unlock()

	cmd := m.newYtDlpCommand(bin, settings, t, quality, tmp, false, false)
	res, err := cmd.Run(ctx, page)
	legacyMsg := ""
	if err != nil {
		legacyMsg = legacyYtDlpMessage(res, err)
		if _, ok := goytdlp.IsParsingError(err); ok {
			// 旧版 yt-dlp 不认识新参数：去掉 JS runtime、字幕、进度模板等，只保留最小参数集。
			cmd = m.newYtDlpCommand(bin, settings, t, quality, tmp, true, false)
			res, err = cmd.Run(ctx, page)
		}
	}
	// OpenLoad/PhantomJS 分支已经被 yt-dlp 移除，更新 yt-dlp 也修不好。
	// 改为强制 Generic extractor 再试一次，避免旧 URL 直接死在废弃解析器上。
	if err != nil && legacyMsg != "" {
		cmd = m.newYtDlpCommand(bin, settings, t, quality, tmp, false, true)
		res, err = cmd.Run(ctx, page)
		if err != nil {
			if _, ok := goytdlp.IsParsingError(err); ok {
				cmd = m.newYtDlpCommand(bin, settings, t, quality, tmp, true, true)
				res, err = cmd.Run(ctx, page)
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		msg := ""
		if res != nil {
			msg = strings.TrimSpace(res.Stderr)
		}
		if msg == "" {
			msg = err.Error()
		}
		if legacyMsg != "" {
			msg = legacyMsg
		}
		if hint := ytdlp.Explain(msg); hint != msg {
			return fmt.Errorf("yt-dlp 下载失败: %s（原始提示：%s）", hint, tailText(msg, 800))
		}
		return fmt.Errorf("yt-dlp 下载失败: %s", tailText(msg, 1200))
	}
	src, err := largestMedia(tmp)
	if err != nil {
		return err
	}
	if st, err := os.Stat(src); err == nil {
		m.mu.Lock()
		t.M.Bytes = st.Size()
		t.M.Total = st.Size()
		m.mu.Unlock()
	}
	final, _ := m.pathsFor(t)
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return err
	}
	_ = os.Remove(final)
	if strings.EqualFold(filepath.Ext(src), ".mp4") {
		if err := os.Rename(src, final); err != nil {
			return err
		}
		m.moveSubtitles(tmp, src, final)
		m.setFinalTaskSize(t, final)
		return nil
	}
	// 非 mp4 容器尝试无损转封装，失败时给出明确错误，避免写入坏文件。
	ff := proc.FindFFmpeg(settings.FFmpeg)
	if ff == "" {
		return fmt.Errorf("下载完成但文件是 %s，需要 ffmpeg 转封装为 mp4", filepath.Ext(src))
	}
	part := final + ".part"
	_ = os.Remove(part)
	ffCmd := exec.CommandContext(ctx, ff, "-y", "-i", src, "-c", "copy", "-movflags", "+faststart", "-f", "mp4", part)
	proc.HideWindow(ffCmd)
	var ffErr bytes.Buffer
	ffCmd.Stderr = &ffErr
	if err := ffCmd.Run(); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("ffmpeg 转封装失败: %s", tailText(strings.TrimSpace(ffErr.String()), 800))
	}
	if err := os.Rename(part, final); err != nil {
		_ = os.Remove(part)
		return err
	}
	m.moveSubtitles(tmp, src, final)
	m.setFinalTaskSize(t, final)
	return nil
}

// legacyYtDlpMessage 返回命中的 OpenLoad/PhantomJS 原始报错；没命中返回空。
func legacyYtDlpMessage(res *goytdlp.Result, err error) string {
	msg := ""
	if res != nil {
		msg = strings.TrimSpace(res.Stderr)
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	if ytdlp.IsLegacyOpenLoad(msg) {
		return msg
	}
	return ""
}

// applyProxyConfig 把代理模式写进下载命令；跟随系统时不传 --proxy，保留 no_proxy 生效。
func applyProxyConfig(cmd *goytdlp.Command, cfg netproxy.Config) {
	eff := cfg.Effective()
	for k, v := range eff.Env() {
		cmd.SetEnvVar(k, v)
	}
	if args := eff.YtdlpArgs(); len(args) == 2 {
		cmd.Proxy(args[1])
	}
}

// newYtDlpCommand 构造 yt-dlp 下载命令；minimal 用于旧版参数解析失败后的兜底，
// generic 用于 OpenLoad/PhantomJS 废弃分支的兜底。
func (m *Manager) newYtDlpCommand(bin string, s Settings, t *Task, quality, tmp string, minimal, generic bool) *goytdlp.Command {
	ff := proc.FindFFmpeg(s.FFmpeg)
	cmd := goytdlp.New().
		SetExecutable(bin).
		Format(ytdlp.FormatSelector(quality)).
		MergeOutputFormat("mp4").
		NoPlaylist().
		IgnoreConfig().
		NoWarnings().
		Output(filepath.Join(tmp, "%(title).200B [%(id)s].%(ext)s")).
		// Windows 下必须用独立进程组：取消时 Go 先发 CTRL_BREAK，yt-dlp 才有机会收掉 ffmpeg。
		SetSeparateProcessGroup(true).
		SetCancelMaxWait(3 * time.Second)
	if generic {
		cmd.ForceGenericExtractor()
	}
	if !minimal {
		cmd.FormatSort("res,ext:mp4:m4a").
			Newline().
			SocketTimeout(20).
			Retries("3")
	}
	if ff != "" {
		cmd.FFmpegLocation(filepath.Dir(ff))
	}
	applyProxyConfig(cmd, s.Proxy)
	// cookies.txt 由用户显式指定；Reelkeep 只把路径交给 yt-dlp，不读取内容。
	if ck := strings.TrimSpace(s.YtDlpCookies); ck != "" {
		cmd.Cookies(ck)
	}
	if !minimal {
		if v := strings.TrimSpace(s.YtDlpImpersonate); v != "" {
			cmd.Impersonate(v)
		}
		if v := strings.TrimSpace(s.YtDlpCookiesFromBrowser); v != "" {
			cmd.CookiesFromBrowser(v)
		}
	}
	if !minimal {
		if js := ytdlp.FindJSRuntime(s.YtDlpJSRuntime); js != "" {
			cmd.JsRuntimes(js)
		}
		// 字幕转 srt 依赖 ffmpeg；没有 ffmpeg 时宁可不下载字幕，也不让整条任务失败。
		if s.YtDlpSubtitles && ff != "" {
			if langs := ytdlp.SubtitleLangs(s.YtDlpSubtitleLangs); len(langs) > 0 {
				cmd.WriteSubs().SubLangs(strings.Join(langs, ",")).ConvertSubs("srt")
			}
		}
	}
	addYtDlpHeaders(cmd, t)
	if !minimal {
		cmd.ProgressFunc(500*time.Millisecond, func(u goytdlp.ProgressUpdate) {
			m.applyYtDlpProgress(t, u)
		})
	}
	cmd.SetEnvVar("TMP", tmp).
		SetEnvVar("TEMP", tmp).
		SetEnvVar("TMPDIR", tmp).
		SetEnvVar("PYTHONIOENCODING", "utf-8")
	return cmd
}

// addYtDlpHeaders 把任务头交给 yt-dlp，但跳过凭据：Cookie 只走 cookies.txt。
func addYtDlpHeaders(cmd *goytdlp.Command, t *Task) {
	for k, v := range parseHeaders(t.M.Headers) {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" || strings.ContainsAny(k+v, "\r\n") {
			continue
		}
		switch strings.ToLower(k) {
		case "cookie", "authorization", "proxy-authorization":
			continue
		}
		cmd.AddHeaders(k + ": " + v)
	}
}

func (m *Manager) setFinalTaskSize(t *Task, path string) {
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	m.mu.Lock()
	t.M.Bytes = st.Size()
	t.M.Total = st.Size()
	m.mu.Unlock()
}

// moveSubtitles 把 yt-dlp 产出的字幕移到媒体文件旁边，命名 <uid>.<lang>.srt。
// 字幕失败不影响下载终态，只返回已移动的文件列表。
func (m *Manager) moveSubtitles(tmp, media, final string) []string {
	base := strings.TrimSuffix(filepath.Base(media), filepath.Ext(media))
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return nil
	}
	finalDir := filepath.Dir(final)
	finalBase := strings.TrimSuffix(filepath.Base(final), filepath.Ext(final))
	var moved []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".srt", ".vtt", ".ass":
		default:
			continue
		}
		if !strings.HasPrefix(name, base+".") {
			continue
		}
		lang := strings.TrimSuffix(strings.TrimPrefix(name[len(base):], "."), filepath.Ext(name))
		lang = strings.Trim(lang, " .")
		if lang == "" {
			continue
		}
		dest := filepath.Join(finalDir, finalBase+"."+lang+ext)
		if err := os.Rename(filepath.Join(tmp, name), dest); err != nil {
			m.logf("download", "移动字幕失败: "+err.Error())
			continue
		}
		moved = append(moved, dest)
	}
	return moved
}

// applyYtDlpProgress 把 go-ytdlp 的进度回调写进任务。
//
// 分轨下载（视频轨、音频轨）各自从 0 开始，且 yt-dlp 的字节数不单调；
// 因此按 ProgressUpdate.ID 分别累计，再把所有分轨的字节数相加。
func (m *Manager) applyYtDlpProgress(t *Task, u goytdlp.ProgressUpdate) {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	switch u.Status {
	case goytdlp.ProgressStatusPostProcessing:
		t.phase = "merging"
	case goytdlp.ProgressStatusDownloading:
		t.phase = "downloading"
	}
	key := strings.TrimSpace(u.ID)
	if key == "" {
		key = strings.TrimSpace(u.Filename)
	}
	if key != "" {
		if t.ytFiles == nil {
			t.ytFiles = map[string]*ytFileProgress{}
		}
		f := t.ytFiles[key]
		if f == nil {
			f = &ytFileProgress{}
			t.ytFiles[key] = f
		}
		if d := int64(u.DownloadedBytes); d > f.downloaded {
			f.downloaded = d
		}
		if u.TotalBytes > 0 {
			f.total = int64(u.TotalBytes)
		}
		if u.Status.IsCompletedType() {
			f.finished = true
			if f.total > 0 && f.downloaded < f.total {
				f.downloaded = f.total
			}
		}
	}
	var downloaded, total int64
	for _, f := range t.ytFiles {
		downloaded += f.downloaded
		total += f.total
	}
	if downloaded == 0 && total == 0 {
		downloaded, total = int64(u.DownloadedBytes), int64(u.TotalBytes)
	}
	if downloaded > t.M.Bytes {
		t.M.Bytes = downloaded
	}
	if total > t.M.Total {
		t.M.Total = total
	}
	if downloaded > 0 {
		if t.lastAt.IsZero() || downloaded < t.lastBytes {
			t.lastAt, t.lastBytes = now, downloaded
		} else if dt := now.Sub(t.lastAt).Seconds(); dt >= 0.3 {
			t.speed = int64(float64(downloaded-t.lastBytes) / dt)
			t.lastAt, t.lastBytes = now, downloaded
		}
	}
}

func largestMedia(dir string) (string, error) {
	var best string
	var bestSize int64
	bestVideo := false
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".part", ".ytdl", ".json", ".jpg", ".jpeg", ".png", ".webp", ".vtt", ".srt", ".ass", ".description":
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		video := ext == ".mp4" || ext == ".mkv" || ext == ".webm" || ext == ".mov" || ext == ".flv" || ext == ".ts"
		if video && !bestVideo {
			best, bestSize, bestVideo = path, info.Size(), true
			return nil
		}
		if video == bestVideo && info.Size() > bestSize {
			best, bestSize = path, info.Size()
		}
		return nil
	})
	if best == "" {
		return "", errors.New("yt-dlp 没有产出媒体文件")
	}
	return best, nil
}

func tailText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "…" + string(r[len(r)-n:])
}
