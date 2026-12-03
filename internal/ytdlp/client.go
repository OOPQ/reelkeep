// Package ytdlp 封装可选的 yt-dlp 外部解析器。
//
// 命令行参数、JSON 输出解析都交给 go-ytdlp（github.com/lrstanley/go-ytdlp），
// 这里只做 Reelkeep 需要的字段映射和中文错误提示。站点解析与格式选择尽量保持
// yt-dlp 自己的逻辑：解析用 bv*+ba/b，最终选中哪些流以 yt-dlp 返回的
// requested_formats 为准，不再自己给格式打分。
package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	goytdlp "github.com/lrstanley/go-ytdlp"

	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/proc"
)

// ErrNotInstalled 表示没有找到可用的 yt-dlp。
var ErrNotInstalled = errors.New("没有找到 yt-dlp，请先在设置里填写路径或自动下载")

// ErrNeedsMerge 表示站点只提供分离的音视频流，需要交给 yt-dlp 合并下载。
var ErrNeedsMerge = errors.New("这个链接需要合并音视频流")

// Format 是 yt-dlp 返回的单个格式（只保留 Reelkeep 需要的字段）。
type Format struct {
	FormatID       string            `json:"format_id"`
	URL            string            `json:"url"`
	Ext            string            `json:"ext"`
	Protocol       string            `json:"protocol"`
	VCodec         string            `json:"vcodec"`
	ACodec         string            `json:"acodec"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	FPS            float64           `json:"fps"`
	TBR            float64           `json:"tbr"`
	Filesize       int64             `json:"filesize"`
	FilesizeApprox int64             `json:"filesize_approx"`
	FormatNote     string            `json:"format_note"`
	HTTPHeaders    map[string]string `json:"http_headers"`
}

// Subtitle 是一个字幕轨道。
type Subtitle struct {
	Ext  string `json:"ext"`
	URL  string `json:"url"`
	Name string `json:"name"`
}

// Thumbnail 是视频封面候选。
type Thumbnail struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Info 是解析后的视频信息（只保留 Reelkeep 需要的字段）。
type Info struct {
	ID               string                `json:"id"`
	Title            string                `json:"title"`
	Description      string                `json:"description"`
	Thumbnail        string                `json:"thumbnail"`
	Thumbnails       []Thumbnail           `json:"thumbnails"`
	WebpageURL       string                `json:"webpage_url"`
	OriginalURL      string                `json:"original_url"`
	Extractor        string                `json:"extractor"`
	ExtractorKey     string                `json:"extractor_key"`
	Duration         float64               `json:"duration"`
	UploadDate       string                `json:"upload_date"`
	Uploader         string                `json:"uploader"`
	UploaderURL      string                `json:"uploader_url"`
	Channel          string                `json:"channel"`
	ChannelURL       string                `json:"channel_url"`
	Availability     string                `json:"availability"`
	HasDRM           string                `json:"has_drm"`
	LiveStatus       string                `json:"live_status"`
	ViewCount        int64                 `json:"view_count"`
	LikeCount        int64                 `json:"like_count"`
	URL              string                `json:"url"`
	Ext              string                `json:"ext"`
	Protocol         string                `json:"protocol"`
	Width            int                   `json:"width"`
	Height           int                   `json:"height"`
	Formats          []Format              `json:"formats"`
	RequestedFormats []Format              `json:"requested_formats,omitempty"`
	Subtitles        map[string][]Subtitle `json:"subtitles"`
	Entries          []Info                `json:"entries"`
}

// Direct 是从 yt-dlp 选中的格式里拿到的可直接交给现有下载器的地址。
type Direct struct {
	URL        string
	Mode       string // http | hls
	FormatID   string
	Ext        string
	Protocol   string
	Width      int
	Height     int
	Filesize   int64
	FormatNote string
	Headers    map[string]string
}

// Client 是一个线程安全的 yt-dlp 调用器。
type Client struct {
	mu        sync.RWMutex
	path      string
	proxy     netproxy.Config
	cookies   string
	jsRuntime string
	// impersonate 是 yt-dlp 的 --impersonate 值（如 chrome）；空表示不启用。
	impersonate string
	// cookiesFromBrowser 是 --cookies-from-browser 值（如 chrome）；空表示不使用。
	cookiesFromBrowser string
	timeout            time.Duration
}

// New 创建客户端；path 为空时会根据 Find 自动查找。
func New(path string) *Client {
	c := &Client{timeout: 120 * time.Second, proxy: netproxy.NewConfig("system", "")}
	if p := Find(path); p != "" {
		c.path = p
	} else {
		c.path = strings.TrimSpace(path)
	}
	return c
}

// SetPath 更新 yt-dlp 路径；空值表示重新自动查找。
func (c *Client) SetPath(path string) {
	if c == nil {
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		path = Find("")
	}
	c.mu.Lock()
	c.path = path
	c.mu.Unlock()
}

// SetProxyConfig 更新代理模式（跟随系统 / 不用代理 / 手动）。
func (c *Client) SetProxyConfig(cfg netproxy.Config) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.proxy = cfg
	c.mu.Unlock()
}

// SetProxy 是旧调用方的兼容入口：空字符串表示跟随系统，非空按手动代理处理。
func (c *Client) SetProxy(proxy string) {
	proxy = strings.TrimSpace(proxy)
	if proxy == "" {
		c.SetProxyConfig(netproxy.NewConfig("system", ""))
		return
	}
	c.SetProxyConfig(netproxy.NewConfig("manual", proxy))
}

// ProxyConfig 返回当前代理模式。
func (c *Client) ProxyConfig() netproxy.Config {
	if c == nil {
		return netproxy.NewConfig("system", "")
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.proxy
}

// SetCookies 指定 Netscape cookies.txt。Reelkeep 只保存路径，不读取文件内容；
// 文件由 yt-dlp 自己解析。空字符串表示不使用 Cookie。
func (c *Client) SetCookies(path string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.cookies = strings.TrimSpace(path)
	c.mu.Unlock()
}

// Cookies 返回当前 cookies.txt 路径。
func (c *Client) Cookies() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cookies
}

// SetImpersonate 设置 --impersonate（例如 chrome / chrome-110）；空表示关闭。
func (c *Client) SetImpersonate(v string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.impersonate = strings.TrimSpace(v)
	c.mu.Unlock()
}

// Impersonate 返回当前浏览器伪装配置。
func (c *Client) Impersonate() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.impersonate
}

// SetCookiesFromBrowser 设置 --cookies-from-browser（例如 chrome / firefox）。
func (c *Client) SetCookiesFromBrowser(v string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.cookiesFromBrowser = strings.TrimSpace(v)
	c.mu.Unlock()
}

// CookiesFromBrowser 返回浏览器 Cookie 来源。
func (c *Client) CookiesFromBrowser() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cookiesFromBrowser
}

// SetJSRuntime 设置 JavaScript runtime（deno / bun / node / auto / off）。
// "auto" 或空表示自动查找；"off" 表示不传 --js-runtimes。
func (c *Client) SetJSRuntime(v string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.jsRuntime = strings.TrimSpace(v)
	c.mu.Unlock()
}

// JSRuntime 返回实际可用的 JavaScript runtime（"name:path"）；没有时返回空。
func (c *Client) JSRuntime() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	v := c.jsRuntime
	c.mu.RUnlock()
	return FindJSRuntime(v)
}

// Path 返回当前使用的可执行文件路径。
func (c *Client) Path() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.path
}

// Available 表示可执行文件存在。
func (c *Client) Available() bool {
	p := c.Path()
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Version 返回 yt-dlp 版本号。
func (c *Client) Version(ctx context.Context) (string, error) {
	if !c.Available() {
		return "", ErrNotInstalled
	}
	return VersionAt(ctx, c.Path())
}

// Extract 解析一个 http(s) 链接。
func (c *Client) Extract(ctx context.Context, rawURL string) (Info, error) {
	if !c.Available() {
		return Info{}, ErrNotInstalled
	}
	if _, err := ValidateURL(rawURL); err != nil {
		return Info{}, err
	}
	rawURL = strings.TrimSpace(rawURL)
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	c.mu.RLock()
	proxy, cookies := c.proxy, c.cookies
	c.mu.RUnlock()
	js := c.JSRuntime()

	infos, result, err := c.extract(ctx, rawURL, proxy, cookies, js)
	if err != nil {
		if _, ok := goytdlp.IsParsingError(err); ok {
			// 旧版 yt-dlp 不认识新参数：先去掉 --js-runtimes，再退到最小参数集。
			if js != "" {
				infos, result, err = c.extract(ctx, rawURL, proxy, cookies, "")
			}
			if err != nil {
				if _, ok := goytdlp.IsParsingError(err); ok {
					infos, result, err = c.extractMinimal(ctx, rawURL, proxy, cookies)
				}
			}
		}
	}
	if err != nil && isOpenLoadError(result, err) {
		// OpenLoad/PhantomJS 分支已被移除，更新 yt-dlp 不会恢复。
		// 强制 Generic extractor 再试一次，给普通 HTML/播放器页面一条兜底。
		gi, gr, gerr := c.extractGeneric(ctx, rawURL, proxy, cookies, js, false)
		if _, ok := goytdlp.IsParsingError(gerr); ok {
			gi, gr, gerr = c.extractGeneric(ctx, rawURL, proxy, cookies, "", true)
		}
		if gerr == nil {
			infos, result, err = gi, gr, nil
		}
	}
	if err != nil {
		return Info{}, extractError(result, err)
	}
	if len(infos) == 0 {
		return Info{}, errors.New("yt-dlp 没有返回视频信息（可能需要登录或站点暂不支持）")
	}
	infos = goytdlp.FlattenExtractedInfo(infos)
	chosen := firstPlayable(infos)
	if chosen == nil {
		return Info{}, errors.New("yt-dlp 没有返回可播放的视频信息（可能需要登录或站点暂不支持）")
	}
	info := fromExtracted(chosen, 0)
	if strings.TrimSpace(info.WebpageURL) == "" {
		info.WebpageURL = rawURL
	}
	if info.ID == "" && info.Title == "" && len(info.Formats) == 0 && info.URL == "" {
		return Info{}, errors.New("yt-dlp 没有返回视频信息（可能需要登录或站点暂不支持）")
	}
	return info, nil
}

// Extractors 返回当前 yt-dlp 支持的 extractor 名称（去重后的基础名）。
func (c *Client) Extractors(ctx context.Context) ([]string, error) {
	if !c.Available() {
		return nil, ErrNotInstalled
	}
	res, err := c.baseCommand(c.ProxyConfig(), "").NoWarnings().ListExtractors(ctx)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		base := name
		if i := strings.IndexByte(base, ':'); i > 0 {
			base = base[:i]
		}
		key := strings.ToLower(base)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, base)
	}
	return out, nil
}

// List 用 yt-dlp 的 --flat-playlist 枚举播放列表/频道/搜索页。
// 返回的 Info 只保证 ID/标题/页面地址可用；详情由后续 Provider 解析补全。
func (c *Client) List(ctx context.Context, rawURL string, limit int) ([]Info, error) {
	if !c.Available() {
		return nil, ErrNotInstalled
	}
	if _, err := ValidateURL(rawURL); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	c.mu.RLock()
	proxy, cookies := c.proxy, c.cookies
	c.mu.RUnlock()
	js := c.JSRuntime()

	infos, result, err := c.listExtract(ctx, rawURL, proxy, cookies, js, limit)
	if err != nil {
		if _, ok := goytdlp.IsParsingError(err); ok {
			if js != "" {
				infos, result, err = c.listExtract(ctx, rawURL, proxy, cookies, "", limit)
			}
			if err != nil {
				if _, ok := goytdlp.IsParsingError(err); ok {
					infos, result, err = c.listMinimal(ctx, rawURL, proxy, cookies, limit)
				}
			}
		}
	}
	if err != nil && isOpenLoadError(result, err) {
		// 榜单页也可能被 yt-dlp 误判进 OpenLoad 分支；强制 Generic 再枚举一次。
		gi, gr, gerr := c.listGeneric(ctx, rawURL, proxy, cookies, js, limit, false)
		if _, ok := goytdlp.IsParsingError(gerr); ok {
			gi, gr, gerr = c.listGeneric(ctx, rawURL, proxy, cookies, "", limit, true)
		}
		if gerr == nil {
			infos, result, err = gi, gr, nil
		}
	}
	if err != nil {
		return nil, extractError(result, err)
	}
	infos = goytdlp.FlattenExtractedInfo(infos)
	out := make([]Info, 0, len(infos))
	for _, e := range infos {
		if e == nil {
			continue
		}
		out = append(out, fromExtracted(e, 0))
	}
	return out, nil
}

func (c *Client) listExtract(ctx context.Context, rawURL string, proxy netproxy.Config, cookies, js string, limit int) ([]*goytdlp.ExtractedInfo, *goytdlp.Result, error) {
	cmd := c.baseCommand(proxy, cookies).FlatPlaylist()
	if limit > 0 {
		cmd.PlaylistEnd(limit)
	}
	if js != "" {
		cmd.JsRuntimes(js)
	}
	return cmd.ExtractInfo(ctx, rawURL)
}

func (c *Client) listMinimal(ctx context.Context, rawURL string, proxy netproxy.Config, cookies string, limit int) ([]*goytdlp.ExtractedInfo, *goytdlp.Result, error) {
	cmd := c.minimalCommand(proxy, cookies).FlatPlaylist()
	if limit > 0 {
		cmd.PlaylistEnd(limit)
	}
	return cmd.ExtractInfo(ctx, rawURL)
}

// listGeneric 强制用 Generic extractor 枚举；legacy 为 true 时用旧版隐藏参数。
func (c *Client) listGeneric(ctx context.Context, rawURL string, proxy netproxy.Config, cookies, js string, limit int, legacy bool) ([]*goytdlp.ExtractedInfo, *goytdlp.Result, error) {
	cmd := c.baseCommand(proxy, cookies).FlatPlaylist()
	if limit > 0 {
		cmd.PlaylistEnd(limit)
	}
	if legacy {
		cmd.ForceGenericExtractor()
	} else {
		cmd.UseExtractors("generic")
	}
	if js != "" {
		cmd.JsRuntimes(js)
	}
	return cmd.ExtractInfo(ctx, rawURL)
}

// extract 调用 go-ytdlp 的 --dump-json，返回解析后的 ExtractedInfo 列表。
func (c *Client) extract(ctx context.Context, rawURL string, proxy netproxy.Config, cookies, js string) ([]*goytdlp.ExtractedInfo, *goytdlp.Result, error) {
	cmd := c.command(proxy, cookies)
	if js != "" {
		cmd.JsRuntimes(js)
	}
	return cmd.ExtractInfo(ctx, rawURL)
}

func (c *Client) extractMinimal(ctx context.Context, rawURL string, proxy netproxy.Config, cookies string) ([]*goytdlp.ExtractedInfo, *goytdlp.Result, error) {
	cmd := c.minimalCommand(proxy, cookies).NoPlaylist()
	return cmd.ExtractInfo(ctx, rawURL)
}

// extractGeneric 强制走 Generic extractor；legacy 为 true 时用旧版隐藏参数。
func (c *Client) extractGeneric(ctx context.Context, rawURL string, proxy netproxy.Config, cookies, js string, legacy bool) ([]*goytdlp.ExtractedInfo, *goytdlp.Result, error) {
	cmd := c.command(proxy, cookies)
	if legacy {
		cmd.ForceGenericExtractor()
	} else {
		cmd.UseExtractors("generic")
	}
	if js != "" {
		cmd.JsRuntimes(js)
	}
	return cmd.ExtractInfo(ctx, rawURL)
}

// isOpenLoadError 判断 yt-dlp 是否落到已移除的 OpenLoad/PhantomJS 分支。
func isOpenLoadError(result *goytdlp.Result, err error) bool {
	msg := ""
	if result != nil {
		msg = strings.TrimSpace(result.Stderr)
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	return IsLegacyOpenLoad(msg)
}

// applyProxy 把代理模式和绕过列表写进 yt-dlp 命令：
// 跟随系统不传 --proxy，交给 HTTP_PROXY/NO_PROXY 环境变量；不用代理显式传 --proxy ""。
func applyProxy(cmd *goytdlp.Command, cfg netproxy.Config) {
	eff := cfg.Effective()
	for k, v := range eff.Env() {
		cmd.SetEnvVar(k, v)
	}
	if args := eff.YtdlpArgs(); len(args) == 2 {
		cmd.Proxy(args[1])
	}
}

// baseCommand 构造 yt-dlp 命令的公共部分（不决定单条还是列表）。
func (c *Client) baseCommand(proxy netproxy.Config, cookies string) *goytdlp.Command {
	cmd := goytdlp.New().
		SetExecutable(c.Path()).
		IgnoreConfig().
		NoWarnings().
		SocketTimeout(20).
		Retries("2").
		Format("bv*+ba/b").
		FormatSort("res,ext:mp4:m4a").
		NoColors()
	applyProxy(cmd, proxy)
	if cookies != "" {
		cmd.Cookies(cookies)
	}
	if v := c.Impersonate(); v != "" {
		cmd.Impersonate(v)
	}
	if v := c.CookiesFromBrowser(); v != "" {
		cmd.CookiesFromBrowser(v)
	}
	// PyInstaller 打包的 yt-dlp 依赖系统临时目录；某些受控环境下
	// 系统 TEMP 不可写，这里固定到 Reelkeep 工具目录下的 tmp。
	tmp := filepath.Join(proc.ToolBinDir(), "tmp")
	_ = os.MkdirAll(tmp, 0o700)
	cmd.SetEnvVar("TMP", tmp).
		SetEnvVar("TEMP", tmp).
		SetEnvVar("TMPDIR", tmp).
		SetEnvVar("PYTHONIOENCODING", "utf-8")
	return cmd
}

// command 构造单条解析命令。格式选择交给 yt-dlp 的 bv*+ba/b；
// 我们只关心最终 requested_formats，不再自己给格式打分。
func (c *Client) command(proxy netproxy.Config, cookies string) *goytdlp.Command {
	return c.baseCommand(proxy, cookies).NoPlaylist()
}

// minimalCommand 是旧版 yt-dlp 的兼容命令：只保留最老的参数。
func (c *Client) minimalCommand(proxy netproxy.Config, cookies string) *goytdlp.Command {
	cmd := goytdlp.New().
		SetExecutable(c.Path()).
		IgnoreConfig().
		NoWarnings().
		Format("bv*+ba/b")
	applyProxy(cmd, proxy)
	if cookies != "" {
		cmd.Cookies(cookies)
	}
	tmp := filepath.Join(proc.ToolBinDir(), "tmp")
	_ = os.MkdirAll(tmp, 0o700)
	cmd.SetEnvVar("TMP", tmp).
		SetEnvVar("TEMP", tmp).
		SetEnvVar("TMPDIR", tmp).
		SetEnvVar("PYTHONIOENCODING", "utf-8")
	return cmd
}

// firstPlayable 从解析结果里挑第一个真正带视频流/直链的条目。
func firstPlayable(infos []*goytdlp.ExtractedInfo) *goytdlp.ExtractedInfo {
	var first *goytdlp.ExtractedInfo
	for _, info := range infos {
		if info == nil {
			continue
		}
		if first == nil {
			first = info
		}
		if strings.TrimSpace(derefString(info.URL)) != "" || len(info.Formats) > 0 {
			return info
		}
	}
	return first
}

// BestDirect 使用 yt-dlp 已选中的 requested_formats：
//   - 1 个音视频合一的格式：直接交给现有下载器；
//   - 2 个及以上（视频轨 + 音频轨）：返回 ErrNeedsMerge，交给下载器的 yt-dlp 合并模式。
//
// 老版本 yt-dlp 或个别站点不返回 requested_formats 时，才回退到 formats 里挑一个
// 音视频合一的直链。
func (i Info) BestDirect() (Direct, error) {
	if len(i.RequestedFormats) == 1 {
		f := i.RequestedFormats[0]
		if strings.TrimSpace(f.URL) != "" {
			return directFromFormat(f), nil
		}
	}
	if len(i.RequestedFormats) > 1 {
		return Direct{}, ErrNeedsMerge
	}
	best := -1
	var bestF Format
	for _, f := range i.Formats {
		if strings.TrimSpace(f.URL) == "" {
			continue
		}
		if !hasCodec(f.VCodec) || !hasCodec(f.ACodec) {
			continue
		}
		score := f.Height * 10
		if strings.EqualFold(f.Ext, "mp4") {
			score += 5000
		}
		switch modeFor(f.Protocol, f.Ext) {
		case "http":
			score += 3000
		case "hls":
			score += 1000
		}
		if f.TBR > 0 {
			score += int(f.TBR) / 10
		}
		if f.Filesize > 0 || f.FilesizeApprox > 0 {
			score++
		}
		if best < 0 || score > best {
			best = score
			bestF = f
		}
	}
	if best >= 0 {
		return directFromFormat(bestF), nil
	}
	if strings.TrimSpace(i.URL) != "" {
		mode := modeFor(i.Protocol, i.Ext)
		if mode == "" {
			mode = "http"
		}
		return Direct{
			URL: i.URL, Mode: mode, Ext: i.Ext, Protocol: i.Protocol,
			Width: i.Width, Height: i.Height,
		}, nil
	}
	if len(i.Formats) > 0 {
		return Direct{}, ErrNeedsMerge
	}
	return Direct{}, errors.New("没有找到可下载的媒体流")
}

// BestVideoSize 返回最高视频轨的宽高，用于展示分辨率。
func (i Info) BestVideoSize() (width, height int) {
	best := -1
	consider := func(f Format) {
		if !hasCodec(f.VCodec) || f.Height <= 0 {
			return
		}
		if best < 0 || f.Height > best {
			best, width, height = f.Height, f.Width, f.Height
		}
	}
	for _, f := range i.RequestedFormats {
		consider(f)
	}
	if best < 0 {
		for _, f := range i.Formats {
			consider(f)
		}
	}
	if best < 0 && i.Height > 0 {
		return i.Width, i.Height
	}
	return width, height
}

func directFromFormat(f Format) Direct {
	mode := modeFor(f.Protocol, f.Ext)
	if mode == "" {
		mode = "http"
	}
	size := f.Filesize
	if size <= 0 {
		size = f.FilesizeApprox
	}
	return Direct{
		URL: f.URL, Mode: mode, FormatID: f.FormatID, Ext: f.Ext, Protocol: f.Protocol,
		Width: f.Width, Height: f.Height, Filesize: size, FormatNote: f.FormatNote,
		Headers: cloneHeaders(f.HTTPHeaders),
	}
}

func modeFor(protocol, ext string) string {
	p := strings.ToLower(strings.TrimSpace(protocol))
	e := strings.ToLower(strings.TrimSpace(ext))
	switch {
	case strings.Contains(p, "m3u8"), e == "m3u8":
		return "hls"
	case p == "http", p == "https", strings.HasPrefix(p, "http"):
		return "http"
	case e == "mp4", e == "webm", e == "mkv", e == "flv", e == "ts":
		return "http"
	default:
		return ""
	}
}

func hasCodec(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v != "" && v != "none"
}

func cloneHeaders(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// fromExtracted 把 go-ytdlp 的强类型结果投影成 Reelkeep 的 Info。
func fromExtracted(e *goytdlp.ExtractedInfo, depth int) Info {
	if e == nil {
		return Info{}
	}
	// ExtractedInfo 嵌入 *ExtractedFormat；没有格式时直接访问 e.HasDRM 会空指针。
	hasDRM := ""
	if f := e.ExtractedFormat; f != nil {
		hasDRM = drmString(f.HasDRM)
	}
	info := Info{
		ID:           strings.TrimSpace(e.ID),
		Title:        derefString(e.Title),
		Description:  derefString(e.Description),
		Thumbnail:    e.ThumbnailURL(),
		WebpageURL:   derefString(e.WebpageURL),
		Extractor:    derefString(e.Extractor),
		ExtractorKey: derefString(e.ExtractorKey),
		Duration:     derefFloat(e.Duration),
		UploadDate:   derefString(e.UploadDate),
		Uploader:     derefString(e.Uploader),
		UploaderURL:  derefString(e.UploaderURL),
		Channel:      derefString(e.Channel),
		ChannelURL:   derefString(e.ChannelURL),
		ViewCount:    int64(derefFloat(e.ViewCount)),
		Availability: availabilityString(e.Availability),
		HasDRM:       hasDRM,
		LiveStatus:   liveStatusString(e.LiveStatus),
		LikeCount:    int64(derefFloat(e.LikeCount)),
		URL:          derefString(e.URL),
		Ext:          strings.TrimSpace(e.Extension),
	}
	// ExtractedInfo 把 ExtractedFormat 作为嵌入指针；个别站点/版本可能没有
	// protocol/width/height，访问前必须判空。
	if f := e.ExtractedFormat; f != nil {
		info.Protocol = derefString(f.Protocol)
		info.Width = int(derefFloat(f.Width))
		info.Height = int(derefFloat(f.Height))
	}
	for _, t := range e.Thumbnails {
		if t == nil || strings.TrimSpace(t.URL) == "" {
			continue
		}
		info.Thumbnails = append(info.Thumbnails, Thumbnail{
			URL: t.URL, Width: derefInt(t.Width), Height: derefInt(t.Height),
		})
	}
	for _, f := range e.Formats {
		if f == nil {
			continue
		}
		info.Formats = append(info.Formats, formatFromExtracted(f))
	}
	for _, f := range e.RequestedFormats {
		if f == nil {
			continue
		}
		info.RequestedFormats = append(info.RequestedFormats, formatFromExtracted(f))
	}
	if len(e.Subtitles) > 0 {
		info.Subtitles = make(map[string][]Subtitle, len(e.Subtitles))
		for lang, subs := range e.Subtitles {
			list := make([]Subtitle, 0, len(subs))
			for _, s := range subs {
				if s == nil {
					continue
				}
				list = append(list, Subtitle{
					Ext: derefString(s.Extension), URL: derefString(s.URL), Name: derefString(s.Name),
				})
			}
			info.Subtitles[lang] = list
		}
	}
	if depth < 3 {
		for _, entry := range e.Entries {
			if entry == nil {
				continue
			}
			info.Entries = append(info.Entries, fromExtracted(entry, depth+1))
		}
	}
	return info
}

func formatFromExtracted(f *goytdlp.ExtractedFormat) Format {
	return Format{
		FormatID:       derefString(f.FormatID),
		URL:            f.URL,
		Ext:            derefString(f.Extension),
		Protocol:       derefString(f.Protocol),
		VCodec:         derefString(f.VCodec),
		ACodec:         derefString(f.ACodec),
		Width:          int(derefFloat(f.Width)),
		Height:         int(derefFloat(f.Height)),
		FPS:            derefFloat(f.FPS),
		TBR:            derefFloat(f.TBR),
		Filesize:       int64(derefInt(f.FileSize)),
		FilesizeApprox: int64(derefInt(f.FileSizeApprox)),
		FormatNote:     derefString(f.FormatNote),
		HTTPHeaders:    f.HTTPHeaders,
	}
}

func availabilityString(v *goytdlp.ExtractedAvailability) string {
	if v == nil {
		return ""
	}
	return string(*v)
}

func liveStatusString(v *goytdlp.ExtractedLiveStatus) string {
	if v == nil {
		return ""
	}
	return string(*v)
}

func drmString(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "true"
		}
	case string:
		return strings.TrimSpace(x)
	}
	return ""
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func derefFloat(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

// ValidateURL 只接受公网 http(s) 地址，避免把本机服务暴露给外部程序。
func ValidateURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("链接为空")
	}
	if len(raw) > 4096 {
		return nil, errors.New("链接过长")
	}
	if strings.HasPrefix(raw, "-") {
		return nil, errors.New("链接格式不对")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("链接格式不对: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("只支持 http/https 链接")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return nil, errors.New("链接缺少域名")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return nil, errors.New("不允许解析本机或局域网地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return nil, errors.New("不允许解析本机或局域网地址")
		}
	}
	return u, nil
}

// FormatDuration 把秒数变成 02:05 / 01:02:05。
func FormatDuration(total int) string {
	if total <= 0 {
		return ""
	}
	if total >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", total/3600, total%3600/60, total%60)
	}
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

// NormalizeDate 把 yt-dlp 的 YYYYMMDD 变成 YYYY-MM-DD。
func NormalizeDate(v string) string {
	v = strings.TrimSpace(v)
	if len(v) == 8 {
		return v[:4] + "-" + v[4:6] + "-" + v[6:]
	}
	return v
}

// extractError 优先用 yt-dlp 的 stderr 做中文提示；没有 stderr 时退回错误本身。
func extractError(result *goytdlp.Result, err error) error {
	msg := ""
	if result != nil {
		msg = strings.TrimSpace(result.Stderr)
	}
	if msg == "" {
		msg = err.Error()
	}
	if hint := errHint(msg); hint != msg {
		return fmt.Errorf("%s（yt-dlp 原始提示：%s）", hint, truncate(msg, 300))
	}
	return fmt.Errorf("yt-dlp 解析失败: %s", truncate(msg, 2000))
}

// Explain 返回给用户看的中文错误提示；匹配不到时返回原文。
func Explain(msg string) string { return errHint(msg) }

// IsLegacyOpenLoad 判断 yt-dlp 是否落到了已移除的 OpenLoad/PhantomJS 分支。
// 该分支依赖停止维护的 PhantomJS，更新 yt-dlp 也不会恢复，调用方应改走网页/浏览器兜底。
func IsLegacyOpenLoad(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "phantomjs") ||
		strings.Contains(lower, "openload") ||
		strings.Contains(lower, "oload")
}

// CodeFor 把 yt-dlp 的报错映射成稳定错误码，供 API 和前端分支使用。
func CodeFor(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case IsLegacyOpenLoad(lower):
		return "ytdlp_legacy"
	case strings.Contains(lower, "drm"):
		return "ytdlp_drm"
	case strings.Contains(lower, "no supported javascript runtime"), strings.Contains(lower, "js runtime"):
		return "ytdlp_js_runtime"
	case strings.Contains(lower, "sign in"), strings.Contains(lower, "login required"),
		strings.Contains(lower, "requires authentication"), strings.Contains(lower, "private video"),
		strings.Contains(lower, "premium"), strings.Contains(lower, "会员"):
		return "ytdlp_auth"
	case strings.Contains(lower, "http error 403"), strings.Contains(lower, "http error 412"),
		strings.Contains(lower, "http error 429"):
		return "ytdlp_blocked"
	case strings.Contains(lower, "unsupported url"), strings.Contains(lower, "no suitable extractor"):
		return "ytdlp_unsupported"
	case strings.Contains(lower, "not available in your country"), strings.Contains(lower, "geo"):
		return "ytdlp_geo"
	case strings.Contains(lower, "video unavailable"), strings.Contains(lower, "has been removed"):
		return "ytdlp_unavailable"
	}
	if msg == "" {
		return ""
	}
	return "ytdlp_failed"
}

// errHint 把 yt-dlp 的英文报错换成用户能看懂、能动手处理的中文提示。
// 匹配不到时返回原文。
func errHint(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "no supported javascript runtime"),
		strings.Contains(lower, "js runtime"):
		return "YouTube 需要 JavaScript runtime（Deno / Bun / Node）：请安装 Deno 或 Bun 后重试；也可以在设置里把 yt-dlp 的 JS runtime 指到已安装的程序"
	case strings.Contains(lower, "sign in to confirm"),
		strings.Contains(lower, "confirm you're not a bot"),
		strings.Contains(lower, "confirm you’re not a bot"):
		return "站点要求登录/人机校验：请在设置 → yt-dlp 里指定 cookies.txt（Reelkeep 只传路径，不读取内容），或换网络/代理后重试"
	case IsLegacyOpenLoad(lower):
		return "这个站点命中了 yt-dlp 已移除的 OpenLoad/PhantomJS 解析分支；PhantomJS 已停止维护，更新 yt-dlp 也不能恢复。" +
			"Reelkeep 会优先自动改用网页/浏览器兜底；仍失败时请直接粘贴 m3u8/mp4 直链"
	case strings.Contains(lower, "only works when logged-in"),
		strings.Contains(lower, "login required"),
		strings.Contains(lower, "sign in to confirm"),
		strings.Contains(lower, "requires authentication"),
		strings.Contains(lower, "this video is only available for registered users"),
		strings.Contains(lower, "private video"),
		strings.Contains(lower, "premium"),
		strings.Contains(lower, "大会员"):
		return "站点要求登录/会员：请在设置 → yt-dlp 里指定 cookies.txt（只复用你账号已有权限的内容）后重试"
	case strings.Contains(lower, "http error 412"),
		strings.Contains(lower, "http error 403"),
		strings.Contains(lower, "http error 429"):
		return "站点风控拦截（" + firstHTTPError(msg) + "）：稍后重试，或在设置里配置代理/Cookie"
	case strings.Contains(lower, "unsupported url"),
		strings.Contains(lower, "no suitable extractor"):
		return "yt-dlp 不认识这个站点"
	case strings.Contains(lower, "requested format is not available"),
		strings.Contains(lower, "unable to extract"),
		strings.Contains(lower, "nsig extraction failed"),
		strings.Contains(lower, "some formats may be missing"):
		return "yt-dlp 解析器可能过期：请先更新 yt-dlp；YouTube 还需要可用的 JS runtime"
	case strings.Contains(lower, "not available in your country"),
		strings.Contains(lower, "geo restricted"),
		strings.Contains(lower, "geo-restricted"):
		return "该视频有地区限制：配置代理后再试"
	case strings.Contains(lower, "video unavailable"),
		strings.Contains(lower, "has been removed"),
		strings.Contains(lower, "does not exist"):
		return "视频不存在或已下架"
	case strings.Contains(lower, "unable to download webpage"),
		strings.Contains(lower, "timed out"),
		strings.Contains(lower, "connection"):
		return "连不上站点（网络/代理问题）：检查代理设置后重试"
	}
	return msg
}

// firstHTTPError 取报错里第一处 HTTP 状态码文本，如 "HTTP Error 412"。
func firstHTTPError(msg string) string {
	lower := strings.ToLower(msg)
	i := strings.Index(lower, "http error ")
	if i < 0 {
		return "网络错误"
	}
	rest := msg[i:]
	if n := len(rest); n > 18 {
		rest = rest[:18]
	}
	return strings.TrimSpace(rest)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// FindJSRuntime 按显式设置、go-ytdlp 缓存、Reelkeep 工具目录、PATH 的顺序查找
// JavaScript runtime。返回 "name:path"（yt-dlp 的 --js-runtimes 语法）；找不到返回空。
//
// prefer 可以是 "auto"/空、"off"、"deno"、"bun"、"node"，或 "bun:C:\path\bun.exe"。
func FindJSRuntime(prefer string) string {
	prefer = strings.TrimSpace(prefer)
	lower := strings.ToLower(prefer)
	if lower == "off" || lower == "none" {
		return ""
	}
	names := []string{"deno", "bun", "node"}
	if lower != "" && lower != "auto" {
		// "bun:C:\path\bun.exe" 这种显式 name:path。
		if i := strings.IndexByte(prefer, ':'); i > 0 && isRuntimeName(prefer[:i]) {
			name, path := strings.ToLower(prefer[:i]), strings.TrimSpace(prefer[i+1:])
			if existingFile(path) != "" {
				return name + ":" + path
			}
			return ""
		}
		// 直接填了可执行文件路径（Windows 盘符也会带冒号）。
		if strings.ContainsAny(prefer, `\/`) || strings.HasSuffix(lower, ".exe") {
			if p := existingFile(prefer); p != "" {
				return runtimeNameFor(p) + ":" + p
			}
			if p, err := exec.LookPath(prefer); err == nil {
				return runtimeNameFor(p) + ":" + p
			}
			return ""
		}
		names = []string{lower}
	}
	// go-ytdlp 的安装缓存（InstallBun 会装到这里）。
	if dir, err := goytdlp.GetCacheDir(); err == nil {
		for _, name := range names {
			if p := existingFile(filepath.Join(dir, exeName(name))); p != "" {
				return name + ":" + p
			}
		}
	}
	// Reelkeep 工具目录（安装包/手动放置）。
	for _, name := range names {
		for _, dir := range []string{proc.ToolBinDir(), filepath.Join(proc.ToolBinDir(), "js")} {
			if p := existingFile(filepath.Join(dir, exeName(name))); p != "" {
				return name + ":" + p
			}
		}
	}
	// PATH。
	for _, name := range names {
		if p, err := exec.LookPath(exeName(name)); err == nil && existingFile(p) != "" {
			return name + ":" + p
		}
	}
	return ""
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func isRuntimeName(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "deno", "bun", "node":
		return true
	}
	return false
}

func runtimeNameFor(path string) string {
	base := strings.ToLower(filepath.Base(path))
	for _, name := range []string{"deno", "bun", "node"} {
		if strings.HasPrefix(base, name) {
			return name
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// Find 按显式路径、PATH、Reelkeep 工具目录、程序目录、常见目录查找。
func Find(explicit string) string {
	if p := existingFile(explicit); p != "" {
		return p
	}
	names := []string{"yt-dlp"}
	if runtime.GOOS == "windows" {
		names = []string{"yt-dlp.exe", "yt-dlp"}
	}
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil && existingFile(p) != "" {
			return p
		}
	}
	name := "yt-dlp"
	if runtime.GOOS == "windows" {
		name = "yt-dlp.exe"
	}
	var candidates []string
	candidates = append(candidates,
		filepath.Join(proc.ToolBinDir(), name),
		filepath.Join(proc.ToolBinDir(), "yt-dlp", name),
	)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, name),
			filepath.Join(dir, "bin", name),
			filepath.Join(dir, "tools", name),
		)
	}
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		candidates = append(candidates,
			filepath.Join(base, "Programs", "yt-dlp", name),
			filepath.Join(base, "yt-dlp", name),
		)
	}
	for _, p := range candidates {
		if existingFile(p) != "" {
			return p
		}
	}
	return ""
}

func existingFile(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

// ToolBinDir 暴露给安装器/设置页显示。
func ToolBinDir() string { return proc.ToolBinDir() }
