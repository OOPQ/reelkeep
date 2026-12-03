package rule

import (
	"context"
	"strings"
	"testing"
)

type fetchFunc func(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error)

func (f fetchFunc) Get(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	return f(ctx, rawURL, headers)
}

// TestDetailURLFallbackAndAutoKind 覆盖「先 view 页、再 embed 页」的详情兜底，
// 以及 kind=auto 按 m3u8 后缀选择 HLS。
func TestDetailURLFallbackAndAutoKind(t *testing.T) {
	pkg, err := Parse([]byte(`{
	  "schema": 1,
	  "id": "fallback",
	  "name": "Fallback",
	  "version": "1.0.0",
	  "baseUrl": "https://example.com",
	  "capabilities": ["scrape", "detail", "download"],
	  "list": {
	    "url": "/list/{page}",
	    "pageSize": 10,
	    "ranks": [{"key": "latest", "label": "最新"}],
	    "item": "a.card",
	    "fields": {"id": {"alternatives": [
	      {"selector": "a", "attr": "href", "regex": "/video/view/(\\d+)"}
	    ]}}
	  },
	  "detail": {
	    "urls": ["{pageUrl}", "/video/embed/{id}"],
	    "fields": {"playable": {"alternatives": [
	      {"raw": true, "regex": "data-src=\"(https?://[^\"]+\\.mp4[^\"]*)\""},
	      {"raw": true, "regex": "(https?://[^\"']+\\.m3u8[^\"']*)"}
	    ]}}
	  },
	  "download": {"kind": "auto", "url": "{playable}"}
	}`))
	if err != nil {
		t.Fatalf("解析包失败: %v", err)
	}
	fetch := fetchFunc(func(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
		switch {
		case strings.Contains(rawURL, "/video/embed/"):
			return []byte(`<script>var u="https://cdn.example.com/v.m3u8?x=1";</script>`), nil
		default:
			return []byte(`<html><body>no media</body></html>`), nil
		}
	})
	rs := New(pkg, fetch)
	row, err := rs.ScrapeURL(context.Background(), "https://example.com/video/view/7")
	if err != nil {
		t.Fatalf("链接抓取失败: %v", err)
	}
	if row.Token != "fallback@7" || row.URL != "https://cdn.example.com/v.m3u8?x=1" {
		t.Fatalf("兜底结果不对: %+v", row)
	}
	if row.DownloadKind != "hls" {
		t.Fatalf("kind=auto 应识别 m3u8，实际 %q", row.DownloadKind)
	}
	spec, err := rs.Resolve(context.Background(), row)
	if err != nil {
		t.Fatalf("Resolve 失败: %v", err)
	}
	if spec.Mode != "hls" {
		t.Fatalf("Resolve mode=%q 期望 hls", spec.Mode)
	}
}

// TestDetailURLsSkipPageURL 确认没有列表页地址时跳过 {pageUrl} 模板。
func TestDetailURLsSkipPageURL(t *testing.T) {
	pkg, err := Parse([]byte(`{
	  "schema": 1, "id": "urls", "name": "URLs", "version": "1.0.0",
	  "baseUrl": "https://example.com", "capabilities": ["scrape", "detail"],
	  "list": {"url": "/list/{page}", "pageSize": 10,
	    "ranks": [{"key": "latest", "label": "最新"}], "item": "a",
	    "fields": {"id": {"selector": "a", "attr": "href"}}},
	  "detail": {"urls": ["{pageUrl}", "/video/embed/{id}"],
	    "fields": {"playable": {"raw": true, "regex": "(https?://[^\"']+\\.m3u8[^\"']*)"}}}
	}`))
	if err != nil {
		t.Fatalf("解析包失败: %v", err)
	}
	urls, err := pkg.DetailURLsFor("7", "")
	if err != nil {
		t.Fatalf("DetailURLsFor 失败: %v", err)
	}
	if len(urls) != 1 || urls[0] != "https://example.com/video/embed/7" {
		t.Fatalf("候选详情页不对: %v", urls)
	}
	if _, err := pkg.DetailURLsFor("7", "https://example.com/view/7"); err != nil {
		t.Fatal(err)
	}
}
