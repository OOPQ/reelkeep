// Package ytdlp 把 yt-dlp 的解析结果适配成 Reelkeep 的 source.Source。
package ytdlp

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
	yt "github.com/OOPQ/reelkeep/internal/ytdlp"
)

// Adapter 实现 source.Source + URLScraper + DownloadResolver + Coverer + Refresher。
type Adapter struct {
	c *yt.Client
}

// New 创建适配器。
func New(c *yt.Client) *Adapter { return &Adapter{c: c} }

// ID 返回源标识。
func (a *Adapter) ID() string { return "ytdlp" }

// Capabilities 返回能力。
func (a *Adapter) Capabilities() []string {
	return []string{"scrape", "detail", "cover", "download"}
}

// Available 表示本机 yt-dlp 可用。
func (a *Adapter) Available() bool { return a != nil && a.c != nil && a.c.Available() }

// Scrape 不支持榜单抓取。
func (a *Adapter) Scrape(ctx context.Context, req source.ScrapeRequest, emit func(model.Row) error) error {
	return errors.New("yt-dlp 源只支持粘贴链接解析，不支持榜单抓取")
}

// HealthCheck 运行 yt-dlp --version。
func (a *Adapter) HealthCheck(ctx context.Context) error {
	if !a.Available() {
		return yt.ErrNotInstalled
	}
	_, err := a.c.Version(ctx)
	return err
}

// ScrapeURL 解析一个页面链接。
func (a *Adapter) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	if !a.Available() {
		return model.Row{}, yt.ErrNotInstalled
	}
	info, err := a.c.Extract(ctx, rawURL)
	if err != nil {
		return model.Row{}, err
	}
	return RowFromInfo(info, rawURL)
}

// Cover 返回解析到的封面。
func (a *Adapter) Cover(ctx context.Context, r model.Row) (string, error) {
	if r.CoverURL == "" {
		return "", errors.New("没有封面")
	}
	return r.CoverURL, nil
}

// Resolve 返回已解析的下载地址。
func (a *Adapter) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	spec := source.DownloadSpec{
		URL: r.URL, Mode: r.DownloadKind, PageURL: r.PageURL,
		Engine: source.EngineForMode(r.DownloadKind), Headers: map[string]string{},
	}
	if spec.Mode == "" {
		spec.Mode = source.ModeYTDLP
		spec.Engine = source.EngineYTDLP
	}
	if r.DownloadHeaders != "" {
		_ = json.Unmarshal([]byte(r.DownloadHeaders), &spec.Headers)
	}
	if strings.TrimSpace(spec.URL) == "" {
		return spec, errors.New("没有播放地址")
	}
	return spec, nil
}

// Refresh 重新解析页面。
func (a *Adapter) Refresh(ctx context.Context, r model.Row) (model.Row, error) {
	page := strings.TrimSpace(r.PageURL)
	if page == "" {
		page = r.URL
	}
	return a.ScrapeURL(ctx, page)
}

// RowFromInfo 把解析结果映射成台账行。
func RowFromInfo(info yt.Info, rawURL string) (model.Row, error) {
	if strings.EqualFold(strings.TrimSpace(info.HasDRM), "true") {
		return model.Row{}, errors.New("该视频受 DRM 保护，Reelkeep 不支持下载")
	}
	direct, err := info.BestDirect()
	needsMerge := errors.Is(err, yt.ErrNeedsMerge)
	if err != nil && !needsMerge {
		return model.Row{}, err
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	nativeID := strings.TrimSpace(info.ID)
	if nativeID == "" {
		nativeID = shortHash(rawURL)
	}
	provider := identity.ProviderFromExtractor(info.ExtractorKey, info.Extractor)
	if provider == "" {
		provider = "web"
	}
	token := identity.Token(provider, nativeID)
	title := strings.TrimSpace(info.Title)
	if title == "" {
		title = rawURL
	}
	page := strings.TrimSpace(info.WebpageURL)
	if page == "" {
		page = rawURL
	}
	cover := strings.TrimSpace(info.Thumbnail)
	if cover == "" {
		for i := len(info.Thumbnails) - 1; i >= 0; i-- {
			if strings.TrimSpace(info.Thumbnails[i].URL) != "" {
				cover = strings.TrimSpace(info.Thumbnails[i].URL)
				break
			}
		}
	}
	seconds := int(info.Duration + 0.5)
	res := ""
	if needsMerge {
		// 分离流没有单一分辨率，用最高视频轨展示。
		if w, h := info.BestVideoSize(); w > 0 && h > 0 {
			res = fmt.Sprintf("%dx%d", w, h)
		}
	} else if direct.Width > 0 && direct.Height > 0 {
		res = fmt.Sprintf("%dx%d", direct.Width, direct.Height)
	}
	headers := map[string]string{}
	for k, v := range direct.Headers {
		// 不把 Cookie / Authorization 写进台账；登录凭据只走 cookies.txt。
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "cookie", "authorization", "proxy-authorization":
			continue
		}
		headers[k] = v
	}
	// 不再自己补 Referer：yt-dlp 返回的 http_headers 就是它下载时会带的头，
	// 额外加 Referer 反而可能让部分 CDN 返回 403。
	if needsMerge {
		headers = map[string]string{}
	}
	headerJSON := ""
	if len(headers) > 0 {
		if b, err := json.Marshal(headers); err == nil {
			headerJSON = string(b)
		}
	}
	extra := map[string]any{
		"provider":     provider,
		"nativeId":     nativeID,
		"tokenVersion": 2,
		"extractor":    strings.TrimSpace(info.Extractor),
		"extractorKey": strings.TrimSpace(info.ExtractorKey),
		"formatId":     direct.FormatID,
		"formatNote":   direct.FormatNote,
		"protocol":     direct.Protocol,
		"uploader":     strings.TrimSpace(info.Uploader),
		"channel":      strings.TrimSpace(info.Channel),
		"webpageUrl":   page,
		"needsMerge":   needsMerge,
		"availability": strings.TrimSpace(info.Availability),
		"hasDrm":       strings.TrimSpace(info.HasDRM),
		"liveStatus":   strings.TrimSpace(info.LiveStatus),
	}
	if len(info.Subtitles) > 0 {
		langs := make([]string, 0, len(info.Subtitles))
		for lang := range info.Subtitles {
			langs = append(langs, lang)
		}
		extra["subtitleLangs"] = langs
	}
	if desc := strings.TrimSpace(info.Description); desc != "" {
		extra["description"] = truncateRunes(desc, 2000)
	}
	extraJSON := ""
	if b, err := json.Marshal(extra); err == nil {
		extraJSON = string(b)
	}
	// Provider 行统一走 yt-dlp 下载：不在台账里保存会过期的签名直链。
	// 音视频合一也由 yt-dlp 在下载时重新解析，换网络/换时间都能续上。
	direct.URL = page
	direct.Mode = "ytdlp"
	headers = map[string]string{}
	headerJSON = ""
	return model.Row{
		Token:           token,
		Status:          "new",
		Engine:          "ytdlp",
		Origin:          "provider",
		Source:          provider,
		SourceID:        nativeID,
		Site:            identity.Label(provider),
		Title:           title,
		CoverURL:        cover,
		URL:             cleanMediaURL(direct.URL),
		PageURL:         page,
		DownloadKind:    direct.Mode,
		DownloadHeaders: headerJSON,
		Extra:           extraJSON,
		Duration:        yt.FormatDuration(seconds),
		Seconds:         intString(seconds),
		Res:             res,
		Views:           int64String(info.ViewCount),
		Likes:           int64String(info.LikeCount),
		Uploaded:        yt.NormalizeDate(info.UploadDate),
		FirstSeen:       now,
		LastSeen:        now,
	}, nil
}

func siteName(info yt.Info) string {
	for _, v := range []string{info.Extractor, info.ExtractorKey} {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return "yt-dlp"
}

// cleanMediaURL 去掉 yt-dlp 加在地址末尾的 "#__youtubedl_smuggle=..." 之类的
// 片段标记：HTTP 请求用不到，留着只会污染文件名和台账。
func cleanMediaURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.IndexByte(raw, '#'); i >= 0 {
		raw = strings.TrimSpace(raw[:i])
	}
	return raw
}

func sanitizeID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return shortHash("ytdlp")
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
		if b.Len() >= 96 {
			break
		}
	}
	out := strings.Trim(b.String(), "._-")
	if out == "" {
		return shortHash(s)
	}
	return out
}

func shortHash(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

func intString(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func int64String(n int64) string {
	if n <= 0 {
		return ""
	}
	return strconv.FormatInt(n, 10)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
