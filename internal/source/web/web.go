// Package web 是通用的「任意视频页面/直链」源，只支持链接抓取。
package web

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/source"
)

// Adapter 实现 source.Source + URLScraper + DownloadResolver。
type Adapter struct{}

// Configure 设置抓取代理（来自应用设置）。
func Configure(cfg netproxy.Config) {
	proxyMu.Lock()
	proxyCfg = cfg
	proxyMu.Unlock()
}

var (
	proxyMu  sync.RWMutex
	proxyCfg netproxy.Config
)

// New 供注册表使用。
func New() source.Source { return &Adapter{} }

// ID 返回源标识。
func (a *Adapter) ID() string { return "web" }

// Capabilities 返回能力。
func (a *Adapter) Capabilities() []string { return []string{"scrape", "download"} }

// Scrape 不支持榜单抓取：web 源必须给 URL。
func (a *Adapter) Scrape(ctx context.Context, req source.ScrapeRequest, emit func(model.Row) error) error {
	return fmt.Errorf("web 源只支持「链接抓取」：请粘贴视频页面或直链")
}

// HealthCheck 无固定站点。
func (a *Adapter) HealthCheck(ctx context.Context) error { return nil }

var mediaRe = regexp.MustCompile(`https?://[^"'\s<>]+\.(?:m3u8|mp4)(?:\?[^"'\s<>]*)?`)
var ldContentRe = regexp.MustCompile(`"contentUrl"\s*:\s*"([^"]+)"`)

// fetchPage 可在测试里替换；referer 为空表示不带。
var fetchPage = fetchReal

// maxIframeDepth 限制「主页面 → 播放器 iframe」的递归层数。
const maxIframeDepth = 3

// ScrapeURL 解析一个页面或直链。
func (a *Adapter) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawURL)), "magnet:") {
		return MagnetRow(rawURL)
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return model.Row{}, fmt.Errorf("链接不合法: %s", rawURL)
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	id := shortHash(rawURL)
	token := "web@" + id

	if isMediaURL(rawURL) {
		return buildRow(token, id, directTitle(rawURL), rawURL, "", rawURL, now, "", "", rawURL), nil
	}

	info, err := a.scrapePage(ctx, rawURL, "", 0, &scrapeSession{visited: map[string]bool{}})
	if err != nil {
		return model.Row{}, err
	}
	if info.Media == "" {
		if info.CandidateError != "" {
			return model.Row{}, fmt.Errorf("%s: %s", info.CandidateError, rawURL)
		}
		return model.Row{}, fmt.Errorf("页面里没有找到 m3u8/mp4: %s", rawURL)
	}
	media := stripFragment(html.UnescapeString(resolveURL(u, strings.TrimSpace(info.Media))))
	// 播放器/嵌入页不是媒体文件：以前会把 https://www.youtube.com/embed/xxx
	// 当成视频直链，结果存下来一个 HTML 页面的 .mp4。这里直接判失败。
	if isPlayerPageURL(media, rawURL) {
		return model.Row{}, fmt.Errorf("页面里只有播放器地址（%s），没有可下载的 m3u8/mp4 直链: %s", media, rawURL)
	}
	if info.Title == "" {
		info.Title = rawURL
	}
	ref := strings.TrimSpace(info.RefPage)
	if ref == "" {
		ref = rawURL
	}
	row := buildRow(token, id, info.Title, rawURL, info.Cover, media, now, info.Duration, info.Seconds, ref)
	row.Extra = candidatesJSON(info.Candidates, media)
	return row, nil
}

// candidatesJSON 把可信候选写入 Row.Extra，供诊断和内部回退；前端不再要求用户选择。
func candidatesJSON(cands []mediaCandidate, chosen string) string {
	if len(cands) == 0 {
		return ""
	}
	sorted := make([]mediaCandidate, len(cands))
	copy(sorted, cands)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].score > sorted[j].score })
	list := make([]mediaCandidate, 0, 6)
	seen := map[string]bool{}
	for _, c := range sorted {
		if seen[c.URL] || !c.Trusted || len(list) >= 6 {
			continue
		}
		seen[c.URL] = true
		list = append(list, mediaCandidate{URL: c.URL, From: c.From, Trusted: c.Trusted, Confidence: c.Confidence, Reason: c.Reason})
	}
	b, err := json.Marshal(map[string]any{"mediaCandidates": list, "chosen": chosen})
	if err != nil {
		return ""
	}
	return string(b)
}

// scrapeSession 限制一次解析的总开销：页面数量、浏览器渲染次数、已访问地址。
// 没有上限时，「页面 A → iframe B → iframe C…」会把人拖死。
type scrapeSession struct {
	visited map[string]bool
	pages   int
	sniffs  int
}

const (
	maxPagesPerScrape  = 8
	maxSniffsPerScrape = 2
)

func (s *scrapeSession) enter(u string) bool {
	if s.visited[u] {
		return false
	}
	s.visited[u] = true
	s.pages++
	return s.pages <= maxPagesPerScrape
}

// scrapePage 解析一个页面：静态 HTML → 浏览器渲染抓包 → 跟进播放器 iframe。
func (a *Adapter) scrapePage(ctx context.Context, rawURL, referer string, depth int, sess *scrapeSession) (pageInfo, error) {
	pageURL := strings.TrimSpace(rawURL)
	if !sess.enter(pageURL) {
		return pageInfo{}, fmt.Errorf("页面地址重复或跟进次数过多: %s", pageURL)
	}
	base, err := url.Parse(pageURL)
	if err != nil || base.Host == "" {
		return pageInfo{}, fmt.Errorf("地址不合法: %s", pageURL)
	}

	body, ferr := fetchPage(ctx, pageURL, referer)
	var info pageInfo
	if ferr == nil {
		doc, derr := goquery.NewDocumentFromReader(bytes.NewReader(body))
		if derr != nil {
			return pageInfo{}, derr
		}
		info = extractPageInfo(doc, body, base)
	}
	// 静态 HTML 里没有真正的播放地址时（很常见：地址由 JS 计算、
	// 或 <video> 是播放器 iframe），用真实浏览器渲染并抓网络请求再试一次。
	// 明确的 404/410 就没必要再开浏览器了。
	if (ferr != nil || info.Media == "" || !isMediaURL(info.Media)) && !deadLink(ferr) && sess.sniffs < maxSniffsPerScrape {
		sess.sniffs++
		info = sniffAndMerge(ctx, pageURL, base, info)
	}
	info.RefPage = pageURL
	if isMediaURL(info.Media) {
		return info, nil
	}
	if depth < maxIframeDepth {
		if child, ok := a.scrapeIframe(ctx, pageURL, base, info, depth, sess); ok {
			return child, nil
		}
	}
	if ferr != nil && info.Media == "" {
		return info, fmt.Errorf("页面请求失败: %w", ferr)
	}
	return info, nil
}

// scrapeIframe 依次跟进页面里的播放器/iframe，拿到第一个真的媒体地址。
func (a *Adapter) scrapeIframe(ctx context.Context, pageURL string, base *url.URL, info pageInfo, depth int, sess *scrapeSession) (pageInfo, bool) {
	for _, src := range iframeCandidates(info, base) {
		if sess.visited[src] {
			continue
		}
		child, err := a.scrapePage(ctx, src, pageURL, depth+1, sess)
		if err != nil || !isMediaURL(child.Media) {
			continue
		}
		merged := info
		merged.Media = child.Media
		merged.RefPage = child.RefPage
		merged.Candidates = child.Candidates
		if merged.Title == "" {
			merged.Title = child.Title
		}
		if merged.Cover == "" {
			merged.Cover = child.Cover
		}
		if merged.Seconds == "" && child.Seconds != "" {
			merged.Duration, merged.Seconds = child.Duration, child.Seconds
		}
		return merged, true
	}
	return pageInfo{}, false
}

// iframeCandidates 列出值得跟进的 iframe 地址：og:video 里的播放器地址优先，
// 其次是 DOM 里的 iframe；播放器/嵌入路径排在前面，最多 4 个。
func iframeCandidates(info pageInfo, base *url.URL) []string {
	var out []string
	seen := map[string]bool{}
	add := func(raw string) {
		raw = strings.TrimSpace(html.UnescapeString(raw))
		lower := strings.ToLower(raw)
		if raw == "" || strings.HasPrefix(lower, "about:") ||
			strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") {
			return
		}
		u, err := url.Parse(resolveURL(base, raw))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return
		}
		s := u.String()
		if seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	if info.Media != "" && !isMediaURL(info.Media) {
		add(info.Media)
	}
	for _, src := range info.Iframes {
		add(src)
	}
	sort.SliceStable(out, func(i, j int) bool { return iframeScore(out[i]) > iframeScore(out[j]) })
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func iframeScore(raw string) int {
	lower := strings.ToLower(raw)
	score := 0
	for _, seg := range []string{"/embed/", "/player", "/e/", "iframe", "video", "play"} {
		if strings.Contains(lower, seg) {
			score++
		}
	}
	return score
}

// statusError 是页面请求返回的 HTTP 状态码错误。
type statusError struct{ code int }

func (e *statusError) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

// deadLink 判断是不是明确失效的链接（404/410/451），这种没必要再开浏览器。
func deadLink(err error) bool {
	var se *statusError
	if errors.As(err, &se) {
		switch se.code {
		case 404, 410, 451:
			return true
		}
	}
	return false
}

// mediaCandidate 是一个候选播放地址，带来源、可信度和排除原因。
type mediaCandidate struct {
	URL        string `json:"url"`
	From       string `json:"from"`
	Poster     string `json:"poster,omitempty"`
	Ad         bool   `json:"-"`
	Trusted    bool   `json:"trusted,omitempty"`
	Confidence int    `json:"confidence,omitempty"`
	Reason     string `json:"reason,omitempty"`
	score      int
}

// pageInfo 是从页面里解析出来的元信息。
type pageInfo struct {
	Title    string
	Cover    string
	Media    string
	Duration string
	Seconds  string
	Iframes  []string
	// Candidates 是页面上找到的所有播放地址候选（按得分从高到低）。
	Candidates []mediaCandidate
	// CandidateError 表示存在候选，但没有任何可信候选。
	CandidateError string
	// RefPage 是真正解析出播放地址的页面（可能是 iframe），下载时当 Referer。
	RefPage string
}

// extractPageInfo 从 DOM/原始 HTML 里提取标题、封面、候选播放地址、时长和 iframe。
func extractPageInfo(doc *goquery.Document, body []byte, base *url.URL) pageInfo {
	var info pageInfo
	info.Title = firstMeta(doc, "meta[property='og:title']", "meta[name='twitter:title']")
	if info.Title == "" {
		info.Title = strings.TrimSpace(doc.Find("title").First().Text())
	}
	info.Cover = resolveURL(base, firstMeta(doc, "meta[property='og:image']", "meta[name='twitter:image']"))

	add := func(raw, from, poster string, ad bool) {
		raw = strings.TrimSpace(html.UnescapeString(raw))
		lower := strings.ToLower(raw)
		if raw == "" || strings.HasPrefix(lower, "blob:") || strings.HasPrefix(lower, "data:") {
			return
		}
		u := resolveURL(base, raw)
		for _, c := range info.Candidates {
			if strings.EqualFold(c.URL, u) {
				return
			}
		}
		p := ""
		if poster != "" {
			p = resolveURL(base, poster)
		}
		info.Candidates = append(info.Candidates, mediaCandidate{URL: u, From: from, Poster: p, Ad: ad})
	}

	add(firstMeta(doc, "meta[property='og:video']", "meta[property='og:video:url']", "meta[name='twitter:player:stream']"), "og:video", "", false)

	// 页面上每个 <video> 都收：广告位常排在正片前面，靠 poster/容器信息区分。
	doc.Find("video").Each(func(_ int, s *goquery.Selection) {
		poster, _ := s.Attr("poster")
		ad := inAdContainer(s)
		if src, ok := s.Attr("src"); ok {
			add(src, "页面视频", poster, ad)
		}
		s.Find("source[src]").Each(func(_ int, ss *goquery.Selection) {
			if v, ok := ss.Attr("src"); ok {
				add(v, "页面视频", poster, ad)
			}
		})
	})

	if m := ldContentRe.FindSubmatch(body); len(m) > 1 {
		add(string(m[1]), "JSON-LD", "", false)
	}
	for _, m := range mediaRe.FindAll(body, 5) {
		add(string(m), "页面源码", "", false)
	}

	doc.Find("iframe[src], frame[src]").Each(func(_ int, s *goquery.Selection) {
		v, ok := s.Attr("src")
		if !ok || len(info.Iframes) >= 8 {
			return
		}
		if u := resolveURL(base, strings.TrimSpace(v)); u != "" {
			info.Iframes = append(info.Iframes, u)
		}
	})
	if v := firstMeta(doc, "meta[property='video:duration']"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			info.Seconds = strconv.Itoa(n)
			info.Duration = formatDuration(n)
		}
	}
	info.Media = pickCandidate(&info)
	return info
}

// pickCandidate 只从可信候选中选择最高分；广告、广告路径和无元数据的
// 多候选页面不猜地址，宁可返回失败也不把广告当正片。
func pickCandidate(info *pageInfo) string {
	best, bestScore := "", -1<<30
	for i := range info.Candidates {
		c := &info.Candidates[i]
		lower := strings.ToLower(c.URL)
		score := 0
		switch c.From {
		case "JSON-LD":
			score += 60
		case "浏览器抓包":
			score += 40
		case "og:video":
			score += 30
		case "页面视频":
			score += 20
		case "页面源码":
			score += 5
		}
		if strings.Contains(lower, ".m3u8") {
			score += 50
			if strings.Contains(lower, "master") || strings.Contains(lower, "index") || strings.Contains(lower, "playlist") {
				score += 10
			}
		}
		if c.Poster != "" && info.Cover != "" && sameImageURL(c.Poster, info.Cover) {
			score += 80
		}
		if c.Ad {
			score -= 120
		}
		badPath := false
		for _, bad := range []string{"advert", "/ads/", "/ad/", "preroll", "banner", "promo", "sponsor", "preview", "trailer", "drm", "cenc", "segment"} {
			if strings.Contains(lower, bad) {
				score -= 60
				badPath = true
			}
		}
		if !isMediaURL(c.URL) {
			score -= 30
		}
		trusted := false
		reason := ""
		switch {
		case c.Ad || badPath:
			reason = "广告容器或广告路径"
		case c.From == "JSON-LD":
			trusted, reason = true, "JSON-LD 视频声明"
		case c.From == "浏览器抓包":
			trusted, reason = true, "浏览器真实媒体请求"
		case c.From == "og:video":
			trusted, reason = true, "页面 og:video"
		case c.Poster != "" && info.Cover != "" && sameImageURL(c.Poster, info.Cover):
			trusted, reason = true, "poster 与页面封面一致"
		case strings.Contains(lower, ".m3u8"):
			trusted, reason = true, "HLS 播放清单"
		default:
			reason = "缺少可信元数据"
		}
		c.score = score
		c.Confidence = score
		c.Trusted = trusted
		c.Reason = reason
		if trusted && score > bestScore {
			best, bestScore = c.URL, score
		}
	}
	if best == "" && len(info.Candidates) > 0 {
		info.CandidateError = "页面里的播放地址都不可信（可能是广告或播放器占位），未生成下载地址"
	}
	return best
}

// sameImageURL 判断两个图片地址是不是同一张（忽略尺寸参数和不同 CDN 前缀）。
func sameImageURL(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if strings.EqualFold(a, b) {
		return true
	}
	ua, erra := url.Parse(a)
	ub, errb := url.Parse(b)
	if erra != nil || errb != nil {
		return false
	}
	na := strings.ToLower(path.Base(ua.Path))
	nb := strings.ToLower(path.Base(ub.Path))
	return na != "" && na != "." && na == nb
}

// inAdContainer 判断节点是否在广告容器里（class/id 里有 ad/promo 之类的词）。
func inAdContainer(s *goquery.Selection) bool {
	cur := s
	for depth := 0; depth < 3; depth++ {
		cur = cur.Parent()
		if cur.Length() == 0 {
			return false
		}
		attr := strings.ToLower(cur.AttrOr("class", "") + " " + cur.AttrOr("id", ""))
		for _, tok := range strings.FieldsFunc(attr, func(r rune) bool {
			return r == ' ' || r == '-' || r == '_' || r == '.'
		}) {
			switch tok {
			case "ad", "ads", "adv", "advert", "advertise", "advertisement", "preroll", "banner", "sponsor", "promo":
				return true
			}
		}
	}
	return false
}

// sniffAndMerge 用浏览器渲染页面，把截获的媒体地址和 DOM 里的元信息合并进 info。
// 浏览器不可用或渲染失败时原样返回 info，不影响静态解析的结果。
func sniffAndMerge(ctx context.Context, rawURL string, base *url.URL, info pageInfo) pageInfo {
	res, err := pageSniffer(ctx, rawURL)
	if err != nil {
		return info
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(res.HTML))
	if err != nil {
		return info
	}
	rendered := extractPageInfo(doc, res.HTML, base)
	if info.Title == "" {
		info.Title = rendered.Title
	}
	if info.Cover == "" {
		info.Cover = rendered.Cover
	}
	if info.Seconds == "" && rendered.Seconds != "" {
		info.Duration, info.Seconds = rendered.Duration, rendered.Seconds
	}
	// 截获的网络请求优先级高：播放器真正在拉的流多半在这里。
	for _, u := range res.Media {
		if u = strings.TrimSpace(u); u != "" {
			info.Candidates = appendCandidate(info.Candidates, mediaCandidate{URL: u, From: "浏览器抓包"})
		}
	}
	for _, c := range rendered.Candidates {
		info.Candidates = appendCandidate(info.Candidates, c)
	}
	info.Iframes = append(info.Iframes, rendered.Iframes...)
	info.Media = pickCandidate(&info)
	return info
}

// appendCandidate 去重后追加候选。
func appendCandidate(list []mediaCandidate, c mediaCandidate) []mediaCandidate {
	for _, e := range list {
		if strings.EqualFold(e.URL, c.URL) {
			return list
		}
	}
	return append(list, c)
}

// MagnetRow 构造磁力任务行。
func MagnetRow(raw string) (model.Row, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return model.Row{}, fmt.Errorf("磁力链接不合法: %w", err)
	}
	hash := ""
	for _, xt := range u.Query()["xt"] {
		if strings.HasPrefix(strings.ToLower(xt), "urn:btih:") {
			hash = strings.TrimSpace(xt[len("urn:btih:"):])
			break
		}
	}
	hash = strings.ToUpper(hash)
	if hash == "" || (len(hash) != 40 && len(hash) != 32) {
		return model.Row{}, errors.New("磁力链接缺少有效的 btih infohash")
	}
	title := strings.TrimSpace(u.Query().Get("dn"))
	if title == "" {
		title = "磁力任务 " + hash[:8]
	}
	return model.Row{
		Token: "magnet@" + strings.ToLower(hash), Status: "new",
		Source: "local", SourceID: hash, Site: "magnet",
		Title: title, PageURL: raw, URL: raw, DownloadKind: "torrent",
	}, nil
}

func buildRow(token, id, title, rawURL, cover, media, now, duration, seconds, refPage string) model.Row {
	kind := "http"
	if isMediaURL(media) && strings.Contains(strings.ToLower(media), ".m3u8") {
		kind = "hls"
	}
	u, _ := url.Parse(rawURL)
	host := ""
	if u != nil {
		host = u.Hostname()
	}
	headers, _ := json.Marshal(map[string]string{"Referer": refererFor(u, rawURL, refPage)})
	return model.Row{
		Token: token, Status: "new", Engine: "web", Origin: "builtin", Source: "web", SourceID: id,
		Site: host, Title: title, URL: media, PageURL: rawURL, CoverURL: cover,
		Duration: duration, Seconds: seconds, DownloadKind: kind,
		DownloadHeaders: string(headers), FirstSeen: now, LastSeen: now,
	}
}

// refererFor 决定下载时带什么 Referer：媒体就在原页面上时用站点首页
// （兼容只校验源的站点），媒体来自播放器 iframe 时用播放器页本身。
func refererFor(page *url.URL, rawURL, refPage string) string {
	if page == nil {
		return ""
	}
	origin := page.Scheme + "://" + page.Host + "/"
	refPage = strings.TrimSpace(refPage)
	if refPage == "" || strings.EqualFold(refPage, strings.TrimSpace(rawURL)) {
		return origin
	}
	rp, err := url.Parse(refPage)
	if err != nil || rp.Host == "" {
		return origin
	}
	out := rp.Scheme + "://" + rp.Host + rp.Path
	if rp.RawQuery != "" {
		out += "?" + rp.RawQuery
	}
	return out
}

// Resolve 返回已解析的下载地址。
func (a *Adapter) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	spec := source.DownloadSpec{
		URL: r.URL, Mode: r.DownloadKind, PageURL: r.PageURL,
		Engine: source.EngineNative, Headers: map[string]string{},
	}
	if spec.Mode == "" {
		spec.Mode = source.ModeHTTP
	}
	if r.DownloadHeaders != "" {
		_ = json.Unmarshal([]byte(r.DownloadHeaders), &spec.Headers)
	}
	if spec.URL == "" {
		return spec, fmt.Errorf("没有播放地址")
	}
	return spec, nil
}

// ---------- 解析小工具 ----------

func shortHash(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

// isPlayerPageURL 判断这个地址是不是播放器/嵌入页，而不是媒体文件本身。
// 这类地址下载下来只会得到一页 HTML，不能当视频地址。
func isPlayerPageURL(media, pageURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(media))
	if lower == "" || isMediaURL(lower) {
		return false
	}
	if lower == strings.ToLower(strings.TrimSpace(pageURL)) {
		return true
	}
	pu, err := url.Parse(lower)
	if err != nil {
		return false
	}
	host := strings.ToLower(pu.Hostname())
	if strings.HasPrefix(host, "player.") || strings.Contains(host, "player.") {
		return true
	}
	path := strings.ToLower(pu.Path)
	for _, seg := range []string{"/embed/", "/player", "/watch", "/iframe/", "/e/"} {
		if strings.Contains(path, seg) {
			return true
		}
	}
	return false
}

// stripFragment 去掉地址里的 #片段（下载请求用不到）。
func stripFragment(s string) string {
	if i := strings.IndexByte(s, '#'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// isMediaURL 判断地址本身是不是媒体文件：看 URL 的 path，而不是整串字符。
// 广告/统计请求常把参数写成 ?u=/video.mp4，按整串匹配会把它当成视频。
func isMediaURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	p := strings.ToLower(strings.TrimSuffix(u.Path, "/"))
	if strings.HasSuffix(p, ".m3u8") || strings.HasSuffix(p, ".mp4") {
		return true
	}
	return false
}

func directTitle(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if base := path.Base(u.Path); base != "" && base != "/" && base != "." {
		return base
	}
	return rawURL
}

func firstMeta(doc *goquery.Document, selectors ...string) string {
	for _, sel := range selectors {
		s := doc.Find(sel).First()
		if s.Length() == 0 {
			continue
		}
		if v, ok := s.Attr("content"); ok {
			if v = strings.TrimSpace(html.UnescapeString(v)); v != "" {
				return v
			}
		}
	}
	return ""
}

func resolveURL(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || base == nil {
		return ref
	}
	if strings.HasPrefix(ref, "//") {
		ref = base.Scheme + ":" + ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(u).String()
}

func formatDuration(total int) string {
	if total <= 0 {
		return ""
	}
	if total >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", total/3600, total%3600/60, total%60)
	}
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

// ---------- 网络 ----------

func fetchReal(ctx context.Context, rawURL, referer string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36")
	if referer = strings.TrimSpace(referer); referer != "" {
		req.Header.Set("Referer", referer)
	}
	tr := &http.Transport{
		DialContext:           safeDial,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConnsPerHost:   4,
	}
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		proxyMu.RLock()
		cfg := proxyCfg
		proxyMu.RUnlock()
		return cfg.Effective().ProxyFor(req)
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: tr}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, &statusError{code: resp.StatusCode}
	}
	return readUntilHTML(resp.Body, 8<<20)
}

func readUntilHTML(r io.Reader, max int64) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 32*1024)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
			if int64(buf.Len()) > max {
				return nil, fmt.Errorf("响应超过 %d 字节", max)
			}
			if buf.Len() > 2048 {
				b := buf.Bytes()
				tail := b
				if len(tail) > 4096 {
					tail = tail[len(tail)-4096:]
				}
				if bytes.Contains(bytes.ToLower(tail), []byte("</html>")) {
					return buf.Bytes(), nil
				}
			}
		}
		if err == io.EOF {
			return buf.Bytes(), nil
		}
		if err != nil {
			return buf.Bytes(), err
		}
	}
}

func safeDial(ctx context.Context, network, addr string) (net.Conn, error) {
	proxyMu.RLock()
	cfg := proxyCfg
	proxyMu.RUnlock()
	eff := cfg.Effective()
	for _, pu := range []*url.URL{eff.HTTP, eff.HTTPS} {
		if pu != nil && netproxy.IsProxyAddr(addr, pu) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
		}
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("解析失败: %s", host)
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	var lastErr error
	for pass := 0; pass < 2; pass++ {
		for _, ip := range ips {
			if ip.IP == nil || ip.IP.IsLoopback() || ip.IP.IsPrivate() || ip.IP.IsLinkLocalUnicast() ||
				ip.IP.IsLinkLocalMulticast() || ip.IP.IsMulticast() || ip.IP.IsUnspecified() {
				continue
			}
			if pass == 0 && ip.IP.To4() == nil {
				continue
			}
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("拒绝访问内网地址: %s", host)
	}
	return nil, lastErr
}
