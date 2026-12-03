package web

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

func TestScrapeURLPage(t *testing.T) {
	old := fetchPage
	defer func() { fetchPage = old }()
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		return []byte(`<html><head>
<meta property="og:title" content="My Video">
<meta property="og:image" content="/cover.jpg">
<meta property="video:duration" content="125">
</head><body><video poster="/cover.jpg"><source src="//cdn.example.com/v.mp4"></video></body></html>`), nil
	}
	a := &Adapter{}
	row, err := a.ScrapeURL(context.Background(), "https://example.com/watch/1")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if row.Title != "My Video" {
		t.Fatalf("标题不对: %q", row.Title)
	}
	if row.CoverURL != "https://example.com/cover.jpg" {
		t.Fatalf("封面应解析为绝对地址: %q", row.CoverURL)
	}
	if row.URL != "https://cdn.example.com/v.mp4" {
		t.Fatalf("媒体地址不对: %q", row.URL)
	}
	if row.DownloadKind != "http" {
		t.Fatalf("kind 不对: %q", row.DownloadKind)
	}
	if !strings.HasPrefix(row.Token, "web@") || row.SourceID == "" {
		t.Fatalf("token 不对: %+v", row)
	}
	if row.Seconds != "125" || row.Duration != "02:05" {
		t.Fatalf("时长不对: seconds=%q duration=%q", row.Seconds, row.Duration)
	}
}

func TestScrapeURLDirectMedia(t *testing.T) {
	a := &Adapter{}
	row, err := a.ScrapeURL(context.Background(), "https://cdn.example.com/path/a.m3u8?token=1")
	if err != nil {
		t.Fatal(err)
	}
	if row.DownloadKind != "hls" || row.URL == "" {
		t.Fatalf("直链应识别为 HLS: %+v", row)
	}
	if row.Title != "a.m3u8" {
		t.Fatalf("标题应取文件名: %q", row.Title)
	}
}

func TestScrapeListUnsupported(t *testing.T) {
	a := &Adapter{}
	err := a.Scrape(context.Background(), source.ScrapeRequest{}, func(m model.Row) error { return nil })
	if err == nil {
		t.Fatal("web 源不应支持榜单抓取")
	}
}

func TestScrapeURLFallsBackToBrowser(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		return []byte(`<html><head><meta property="og:title" content="JS 站"></head>
<body><div id="player"></div></body></html>`), nil
	}
	sniffed := 0
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		sniffed++
		return sniffResult{
			HTML: []byte(`<html><head><meta property="og:image" content="https://example.com/c.jpg"></head>
<body><video src="https://cdn.example.com/v.mp4"></video></body></html>`),
			Media: []string{"https://cdn.example.com/seg-1.ts", "https://cdn.example.com/master.m3u8"},
		}, nil
	}
	row, err := (&Adapter{}).ScrapeURL(context.Background(), "https://example.com/watch/9")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if sniffed != 1 {
		t.Fatalf("静态页面没有播放地址时应调用浏览器，实际调用 %d 次", sniffed)
	}
	if row.URL != "https://cdn.example.com/master.m3u8" {
		t.Fatalf("应优先用截获的 m3u8 主清单: %q", row.URL)
	}
	if row.DownloadKind != "hls" {
		t.Fatalf("kind 应为 hls: %q", row.DownloadKind)
	}
	if row.Title != "JS 站" {
		t.Fatalf("静态标题应保留: %q", row.Title)
	}
	if row.CoverURL != "https://example.com/c.jpg" {
		t.Fatalf("封面应来自渲染后的 DOM: %q", row.CoverURL)
	}
}

func TestScrapeURLEmbedPlayerTriggersBrowser(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		return []byte(`<html><head>
<meta property="og:video" content="https://player.example.com/embed/abc">
<meta property="og:title" content="播放器页"></head><body></body></html>`), nil
	}
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		return sniffResult{Media: []string{"https://cdn.example.com/real.mp4"}}, nil
	}
	row, err := (&Adapter{}).ScrapeURL(context.Background(), "https://example.com/v/abc")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if row.URL != "https://cdn.example.com/real.mp4" {
		t.Fatalf("og:video 是播放器地址时应改用浏览器抓到的直链: %q", row.URL)
	}
}

func TestScrapeURLBrowserFailureKeepsError(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		return []byte(`<html><body>nothing</body></html>`), nil
	}
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		return sniffResult{}, errors.New("没有找到 Chrome")
	}
	_, err := (&Adapter{}).ScrapeURL(context.Background(), "https://example.com/none")
	if err == nil || !strings.Contains(err.Error(), "没有找到 m3u8/mp4") {
		t.Fatalf("浏览器不可用时应保留原错误: %v", err)
	}
}

func TestDeadLink(t *testing.T) {
	if !deadLink(&statusError{code: 404}) || !deadLink(&statusError{code: 410}) {
		t.Fatal("404/410 应判定为死链，不再开浏览器")
	}
	if deadLink(&statusError{code: 403}) || deadLink(nil) || deadLink(errors.New("HTTP 404")) {
		t.Fatal("只有明确的状态码才算死链")
	}
}

func TestPickMedia(t *testing.T) {
	got := pickMedia("https://example.com/v/abc", []string{
		"https://cdn.example.com/a/seg-1.ts",
		"https://cdn.example.com/b/video.mp4",
		"https://cdn.example.com/c/index.m3u8",
	})
	if got != "https://cdn.example.com/c/index.m3u8" {
		t.Fatalf("应优先 m3u8: %q", got)
	}
	if got := pickMedia("https://example.com/v/abc", []string{"https://cdn.example.com/a.mp4"}); got != "https://cdn.example.com/a.mp4" {
		t.Fatalf("没有 m3u8 时应回退 mp4: %q", got)
	}
	if got := pickMedia("https://example.com/v/abc", nil); got != "" {
		t.Fatalf("没有候选时应返回空: %q", got)
	}
	// 同页的推广片/推荐位不应挤掉带页面 ID 的正片。
	got = pickMedia("https://www.pexels.com/video/a-city-3129957/", []string{
		"https://content.example.com/aigc-bundle/promo.mp4",
		"https://videos.example.com/video-files/3129957/3129957-uhd.mp4",
	})
	if got != "https://videos.example.com/video-files/3129957/3129957-uhd.mp4" {
		t.Fatalf("应优先带页面 ID 的地址: %q", got)
	}
}

func TestScrapeURLRejectsPlayerPage(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		return []byte(`<html><head>
<meta property="og:video" content="https://www.youtube.com/embed/abc"></head><body></body></html>`), nil
	}
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		return sniffResult{}, errors.New("没有浏览器")
	}
	_, err := (&Adapter{}).ScrapeURL(context.Background(), "https://www.youtube.com/watch?v=abc")
	if err == nil || !strings.Contains(err.Error(), "播放器") {
		t.Fatalf("播放器地址不应被当成视频直链: %v", err)
	}
}

func TestIsPlayerPageURL(t *testing.T) {
	cases := []struct {
		media, page string
		want        bool
	}{
		{"https://www.youtube.com/embed/de2fWxL4lZ0", "https://www.youtube.com/watch?v=de2fWxL4lZ0", true},
		{"https://player.vimeo.com/video/76979871", "https://vimeo.com/76979871", true},
		{"https://example.com/watch/1", "https://example.com/watch/1", true},
		{"https://cdn.example.com/v.mp4", "https://example.com/watch/1", false},
		{"https://cdn.example.com/hls/master.m3u8", "https://example.com/watch/1", false},
		{"https://cdn.example.com/stream?token=1", "https://example.com/watch/1", false},
	}
	for _, c := range cases {
		if got := isPlayerPageURL(c.media, c.page); got != c.want {
			t.Fatalf("isPlayerPageURL(%q, %q) = %v，期望 %v", c.media, c.page, got, c.want)
		}
	}
}

func TestScrapeURLFollowsPlayerIframe(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	var calls []string
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		calls = append(calls, rawURL+" | ref="+referer)
		switch rawURL {
		case "https://site.example/watch/1":
			return []byte(`<html><head><meta property="og:title" content="私密视频"></head>
<body><iframe src="/embed/abc" allowfullscreen></iframe></body></html>`), nil
		case "https://site.example/embed/abc":
			return []byte(`<html><body><video src="https://cdn.example.com/x/master.m3u8"></video></body></html>`), nil
		}
		return nil, errors.New("unexpected fetch " + rawURL)
	}
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		return sniffResult{}, errors.New("没有浏览器")
	}
	row, err := (&Adapter{}).ScrapeURL(context.Background(), "https://site.example/watch/1")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if row.URL != "https://cdn.example.com/x/master.m3u8" || row.DownloadKind != "hls" {
		t.Fatalf("应跟进 iframe 拿到 m3u8: %+v", row)
	}
	if !strings.Contains(row.DownloadHeaders, "https://site.example/embed/abc") {
		t.Fatalf("Referer 应为播放器页: %s", row.DownloadHeaders)
	}
	// 跟进 iframe 时要带父页 Referer。
	if !strings.Contains(strings.Join(calls, "\n"), "https://site.example/embed/abc | ref=https://site.example/watch/1") {
		t.Fatalf("iframe 请求没带父页 Referer: %v", calls)
	}
}

func TestScrapeURLIframeDepthLimit(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	// 每层都只返回指向下一层的 iframe，永远没有媒体地址。
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		next := rawURL + "/next"
		return []byte(`<html><body><iframe src="` + next + `"></iframe></body></html>`), nil
	}
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		return sniffResult{}, errors.New("没有浏览器")
	}
	_, err := (&Adapter{}).ScrapeURL(context.Background(), "https://site.example/a")
	if err == nil || !strings.Contains(err.Error(), "没有找到 m3u8/mp4") {
		t.Fatalf("递归应有限且最终报找不到直链: %v", err)
	}
}

func TestIsMediaURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://cdn.example.com/v.mp4", true},
		{"https://cdn.example.com/master.m3u8?token=1", true},
		{"https://cdn.example.com/v.mp4/", true},
		{"https://cdn.example.com/cover.mp4.jpg", false},
		// 广告/统计把视频地址塞在参数里，不能被当成视频。
		{"https://ad.example.com/banner.gif?u=https://cdn.example.com/v.mp4", false},
		{"https://ad.example.com/pixel.gif", false},
		{"https://example.com/watch?v=mp4", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isMediaURL(c.url); got != c.want {
			t.Fatalf("isMediaURL(%q) = %v，期望 %v", c.url, got, c.want)
		}
	}
}

func TestPickCandidatePrefersPosterMatch(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		return []byte(`<html><head>
<meta property="og:image" content="https://site.example/thumbs/abc.jpg">
</head><body>
<div class="ad-slot"><video src="https://ads.example/preroll.mp4" poster="https://ads.example/ad.jpg"></video></div>
<video poster="https://site.example/thumbs/abc.jpg"><source src="https://cdn.example.com/real/master.m3u8"></video>
</body></html>`), nil
	}
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		return sniffResult{}, errors.New("没有浏览器")
	}
	row, err := (&Adapter{}).ScrapeURL(context.Background(), "https://site.example/watch/abc")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if row.URL != "https://cdn.example.com/real/master.m3u8" {
		t.Fatalf("应选 poster 与封面一致的正片，而不是广告: %q", row.URL)
	}
	if !strings.Contains(row.Extra, "mediaCandidates") || !strings.Contains(row.Extra, "master.m3u8") {
		t.Fatalf("候选列表应只包含可信正片: %s", row.Extra)
	}
	if strings.Contains(row.Extra, "ads.example/preroll.mp4") {
		t.Fatalf("广告地址不应进入可自动选择的候选: %s", row.Extra)
	}
}

func TestPickCandidatePrefersJSONLD(t *testing.T) {
	oldFetch, oldSniff := fetchPage, pageSniffer
	defer func() { fetchPage, pageSniffer = oldFetch, oldSniff }()
	fetchPage = func(ctx context.Context, rawURL, referer string) ([]byte, error) {
		return []byte(`<html><head>
<meta property="og:image" content="https://site.example/c.jpg">
<script type="application/ld+json">{"@type":"VideoObject","contentUrl":"https://cdn.example.com/real.mp4"}</script>
</head><body><video src="https://ads.example/banner.mp4"></video></body></html>`), nil
	}
	pageSniffer = func(ctx context.Context, rawURL string) (sniffResult, error) {
		return sniffResult{}, errors.New("没有浏览器")
	}
	row, err := (&Adapter{}).ScrapeURL(context.Background(), "https://site.example/watch/2")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if row.URL != "https://cdn.example.com/real.mp4" {
		t.Fatalf("JSON-LD 声明的地址应优先: %q", row.URL)
	}
}

func TestInAdContainer(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<html><body>
<div class="player-wrap"><video id="v1"></video></div>
<div id="ad-slot"><video id="v2"></video></div>
<div class="promo_box"><video id="v3"></video></div>
<div class="video-box"><video id="v4"></video></div>
</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	check := map[string]bool{"#v1": false, "#v2": true, "#v3": true, "#v4": false}
	for sel, want := range check {
		if got := inAdContainer(doc.Find(sel)); got != want {
			t.Fatalf("%s inAdContainer = %v，期望 %v", sel, got, want)
		}
	}
}

func TestSniffWithDeadlineTimeout(t *testing.T) {
	old := sniffAttempt
	defer func() { sniffAttempt = old }()
	sniffAttempt = func(ctx context.Context, rawURL, profileDir string, budget time.Duration) (sniffResult, error) {
		<-make(chan struct{}) // 永远不返回，模拟卡死的页面
		return sniffResult{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := sniffWithDeadline(ctx, "https://example.com", "profile", 30*time.Second)
	if err == nil {
		t.Fatal("卡死时应在超时后返回错误")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("超时后没有及时返回: %s", d)
	}
}
