package web

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// pageSniffer 用真实浏览器打开页面，返回渲染后的 DOM 和截获的媒体地址。
// 单独抽成变量，方便测试替换，也便于在没有浏览器的机器上优雅降级。
var pageSniffer = sniffWithBrowser

// sniffResult 是一次浏览器嗅探的结果。
type sniffResult struct {
	HTML  []byte
	Media []string
}

// browserDisabled 判断是否通过环境变量关闭浏览器兜底。
func browserDisabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("REELKEEP_NO_BROWSER"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// findBrowser 找本机可用的 Chrome/Edge（可用 REELKEEP_BROWSER 覆盖）。
func findBrowser() string {
	if p := strings.TrimSpace(os.Getenv("REELKEEP_BROWSER")); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("LOCALAPPDATA"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
	}
	for _, p := range candidates {
		if p == "" || strings.HasPrefix(p, `\`) || strings.HasPrefix(p, "Google") || strings.HasPrefix(p, "Microsoft") {
			continue // 环境变量缺失时拼出来的相对路径，跳过
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	for _, name := range []string{"chrome", "google-chrome", "chromium", "msedge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// webProfileDir 是「任意链接」源专用的浏览器目录，登录态会留在这里。
func webProfileDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "Reelkeep", "browser", "web")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// sniffGate 保证同一时刻只开一个浏览器：并发抓多条链接时各开一个
// Chrome 会抢同一个 profile 目录，后启动的会直接失败。
var sniffGate = make(chan struct{}, 1)

// sniffMaxDuration 是单次浏览器嗅探的硬上限。Chrome 起不来、页面一直不
// load、CDP 握手卡住时，不能把整条抓取链路拖死。
const sniffMaxDuration = 60 * time.Second

// sniffAttemptBudget 是单次启动尝试的预算；失败后换临时配置目录再试一次。
const sniffAttemptBudget = 30 * time.Second

// sniffWithBrowser 启动无头浏览器加载页面：一边截获网络里的 m3u8/mp4 请求，
// 一边把渲染后的 DOM 取回来（很多站点的播放地址是 JS 生成的，静态 HTML 里没有）。
func sniffWithBrowser(ctx context.Context, rawURL string) (sniffResult, error) {
	if browserDisabled() {
		return sniffResult{}, fmt.Errorf("已通过 REELKEEP_NO_BROWSER 关闭浏览器解析")
	}
	cdpURL := strings.TrimSpace(os.Getenv("REELKEEP_BROWSER_CDP"))
	if findBrowser() == "" && cdpURL == "" {
		return sniffResult{}, fmt.Errorf("没有找到 Chrome/Edge，无法用浏览器解析")
	}
	ctx, cancel := context.WithTimeout(ctx, sniffMaxDuration)
	defer cancel()
	select {
	case sniffGate <- struct{}{}:
		defer func() { <-sniffGate }()
	case <-ctx.Done():
		return sniffResult{}, fmt.Errorf("等待浏览器空闲超时: %w", ctx.Err())
	}

	res, err := sniffWithDeadline(ctx, rawURL, webProfileDir(), sniffAttemptBudget)
	if err == nil || cdpURL != "" {
		return res, err
	}
	// 复用配置目录启动失败时（上一次浏览器没退干净、配置目录被占、Chrome
	// 直接退出等），换一次性目录再试一次——比让整条链路卡在启动上好。
	tmp, terr := os.MkdirTemp("", "reelkeep-web-*")
	if terr != nil {
		return sniffResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	return sniffWithDeadline(ctx, rawURL, tmp, sniffAttemptBudget)
}

// sniffAttempt 可在测试里替换成阻塞/失败的实现。
var sniffAttempt = sniffInProfile

// sniffWithDeadline 保证「即使页面 load 事件永远不触发、CDP 调用不返回」，
// 调用方也能在预算内拿回结果；超时后里面那次尝试自己会因 ctx 取消退出。
func sniffWithDeadline(ctx context.Context, rawURL, profileDir string, budget time.Duration) (sniffResult, error) {
	type outcome struct {
		res sniffResult
		err error
	}
	ch := make(chan outcome, 1)
	go func() {
		r, err := sniffAttempt(ctx, rawURL, profileDir, budget)
		ch <- outcome{res: r, err: err}
	}()
	select {
	case o := <-ch:
		return o.res, o.err
	case <-ctx.Done():
		return sniffResult{}, fmt.Errorf("浏览器解析超时（%s）", budget)
	}
}

// sniffInProfile 用指定配置目录跑一次完整的「启动 → 打开 → 抓包 → 取 DOM」。
func sniffInProfile(ctx context.Context, rawURL, profileDir string, budget time.Duration) (sniffResult, error) {
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	// 远程 CDP：把外部反检测浏览器直接挂上来，不自己启动。
	controlURL := strings.TrimSpace(os.Getenv("REELKEEP_BROWSER_CDP"))
	if controlURL == "" {
		l := launcher.New().
			Headless(true).
			// 不交给 leakless：它启动时要阻塞等浏览器回传 PID，浏览器卡住时会一直等。
			// 这里每次用完都显式 Kill，够用。
			Leakless(false).
			Context(ctx).
			UserDataDir(profileDir).
			Set("disable-blink-features", "AutomationControlled").
			Set("disable-dev-shm-usage").
			Set("no-first-run").
			Set("no-default-browser-check").
			Set("disable-extensions").
			Set("disable-background-networking").
			Set("mute-audio")
		if p := findBrowser(); p != "" {
			l = l.Bin(p)
		}
		if runtime.GOOS == "linux" && os.Geteuid() == 0 {
			l = l.NoSandbox(true)
		}

		type launchResult struct {
			url string
			err error
		}
		ch := make(chan launchResult, 1)
		go func() {
			u, err := l.Launch()
			ch <- launchResult{url: u, err: err}
		}()
		select {
		case r := <-ch:
			if r.err != nil {
				l.Kill()
				return sniffResult{}, fmt.Errorf("启动浏览器失败: %w", r.err)
			}
			controlURL = r.url
		case <-ctx.Done():
			l.Kill()
			return sniffResult{}, fmt.Errorf("启动浏览器超时（%s）", budget)
		}
		defer l.Kill()
	}

	b := rod.New().ControlURL(controlURL).Context(ctx)
	connCh := make(chan error, 1)
	go func() { connCh <- b.Connect() }()
	select {
	case err := <-connCh:
		if err != nil {
			return sniffResult{}, fmt.Errorf("连接浏览器失败: %w", err)
		}
	case <-ctx.Done():
		return sniffResult{}, fmt.Errorf("连接浏览器超时（%s）", budget)
	}
	defer func() { _ = b.Close() }()

	page, err := b.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return sniffResult{}, fmt.Errorf("打开页面失败: %w", err)
	}
	defer func() { _ = page.Close() }()
	page = page.Context(ctx)

	var mu sync.Mutex
	var seen []string
	router := page.HijackRequests()
	if err := router.Add("*", "", func(h *rod.Hijack) {
		// 图片/字体/样式一律不可能是播放地址；广告位经常是 gif/png。
		switch h.Request.Type() {
		case proto.NetworkResourceTypeImage, proto.NetworkResourceTypeFont, proto.NetworkResourceTypeStylesheet:
			h.ContinueRequest(&proto.FetchContinueRequest{})
			return
		}
		if u := strings.TrimSpace(h.Request.URL().String()); isMediaURL(u) {
			mu.Lock()
			seen = append(seen, u)
			mu.Unlock()
		}
		h.ContinueRequest(&proto.FetchContinueRequest{})
	}); err != nil {
		return sniffResult{}, fmt.Errorf("初始化请求拦截失败: %w", err)
	}
	go router.Run()
	defer router.Stop()

	if err := page.Navigate(rawURL); err != nil {
		return sniffResult{}, fmt.Errorf("打开 %s 失败: %w", rawURL, err)
	}
	if err := page.WaitLoad(); err != nil {
		return sniffResult{}, fmt.Errorf("等待加载失败: %w", err)
	}
	// 播放器初始化 / 取流接口大多在 load 之后才发出，多等一小会儿。
	select {
	case <-time.After(1500 * time.Millisecond):
	case <-ctx.Done():
		return sniffResult{}, ctx.Err()
	}
	_ = page.WaitStable(200 * time.Millisecond)

	html, err := page.HTML()
	if err != nil {
		return sniffResult{}, fmt.Errorf("读取页面失败: %w", err)
	}
	const maxHTML = 8 << 20
	body := []byte(html)
	if len(body) > maxHTML {
		body = body[:maxHTML]
	}
	mu.Lock()
	media := append([]string(nil), seen...)
	mu.Unlock()
	return sniffResult{HTML: body, Media: media}, nil
}

// pickMedia 从截获的请求里挑最像播放地址的一个：优先 m3u8 主清单，
// 其次是 mp4；分片（ts/m4s）已经在 isMediaURL 里排除。
// DRM/预览/广告片段降权；地址里带页面 ID（如 /3129957/）的加分，
// 避免同一页面的推广片/推荐位把正片挤掉。
func pickMedia(pageURL string, cands []string) string {
	tokens := pageTokens(pageURL)
	best, bestScore := "", -1<<30
	for _, u := range cands {
		lower := strings.ToLower(u)
		score := 0
		switch {
		case strings.Contains(lower, ".m3u8"):
			score = 100
			if strings.Contains(lower, "master") || strings.Contains(lower, "index") || strings.Contains(lower, "playlist") {
				score += 20
			}
		case strings.Contains(lower, ".mp4"):
			score = 50
			if strings.Contains(lower, "master") || strings.Contains(lower, "index") {
				score += 10
			}
		default:
			continue
		}
		for _, bad := range []string{"drm", "cenc", "segment", "preview", "trailer", "advert", "/ads/", "/ad/", "aigc", "promo", "banner", "logo", "sprite", "pixel", ".gif", ".png", ".jpg"} {
			if strings.Contains(lower, bad) {
				score -= 40
			}
		}
		for _, t := range tokens {
			if strings.Contains(lower, t) {
				score += 30
				break
			}
		}
		if score > bestScore {
			best, bestScore = u, score
		}
	}
	return best
}

// pageTokens 提取页面地址里用来标识这条内容的片段（数字 ID 和长串哈希），
// 用来判断某个媒体地址是不是「这条」视频的。
func pageTokens(pageURL string) []string {
	segs := strings.FieldsFunc(pageURL, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	})
	seen := map[string]bool{}
	var out []string
	for _, s := range segs {
		if len(s) < 4 || len(s) > 64 || seen[s] {
			continue
		}
		// 纯数字 ID 更有区分度；字母串只取较长的哈希。
		digits := true
		for _, r := range s {
			if r < '0' || r > '9' {
				digits = false
				break
			}
		}
		if !digits && len(s) < 8 {
			continue
		}
		seen[s] = true
		out = append(out, strings.ToLower(s))
		if len(out) >= 6 {
			break
		}
	}
	return out
}
