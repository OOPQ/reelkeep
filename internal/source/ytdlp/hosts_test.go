package ytdlp

import "testing"

func TestKnownSite(t *testing.T) {
	known := []struct{ raw, site string }{
		{"https://www.youtube.com/watch?v=abc", "youtube.com"},
		{"https://youtu.be/abc", "youtu.be"},
		{"https://m.youtube.com/watch?v=abc", "youtube.com"},
		{"https://vimeo.com/76979871", "vimeo.com"},
		{"https://x.com/user/status/1", "x.com"},
		{"https://www.bilibili.com/video/BV1xx", "bilibili.com"},
		{"https://vimeo.com.evil.example/1", ""}, // 后缀伪装
	}
	for _, c := range known {
		site, ok := KnownSite(c.raw)
		if c.site == "" {
			if ok {
				t.Fatalf("%s 不应命中热门站，实际 %q", c.raw, site)
			}
			continue
		}
		if !ok || site != c.site {
			t.Fatalf("%s 应命中 %s，实际 %q,%v", c.raw, c.site, site, ok)
		}
	}
	for _, raw := range []string{"", "https://notyoutube.com/x", "https://example.com/v", "magnet:?xt=urn:btih:abc"} {
		if site, ok := KnownSite(raw); ok {
			t.Fatalf("%s 不应命中热门站，实际 %q", raw, site)
		}
	}
}
