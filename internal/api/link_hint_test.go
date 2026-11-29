package api

import "testing"

func TestClassifyLinkError(t *testing.T) {
	cases := []struct {
		msg    string
		kind   string
		action string
	}{
		{"yt-dlp: 这个站点命中了 yt-dlp 已废弃的 OpenLoad 解析分支（依赖 PhantomJS）", "ytdlp_legacy", "update_ytdlp"},
		{"页面里只有播放器地址（https://youtube.com/embed/x），没有可下载的 m3u8/mp4 直链", "player_page", "retry_browser"},
		{"yt-dlp: 站点要求登录；网页解析: 页面里没有找到 m3u8/mp4", "login", "retry_browser"},
		{"网页解析: 页面里没有找到 m3u8/mp4: https://example.com", "not_found", "retry_browser"},
		{"yt-dlp 解析失败: HTTP 412: Precondition Failed", "blocked", "retry_browser"},
	}
	for _, c := range cases {
		h := classifyLinkError(c.msg)
		if h == nil || h.Kind != c.kind {
			t.Fatalf("%q 应归类为 %s: %+v", c.msg, c.kind, h)
		}
		found := false
		for _, a := range h.Actions {
			if a == c.action {
				found = true
			}
		}
		if !found {
			t.Fatalf("%q 应包含动作 %s: %+v", c.msg, c.action, h)
		}
		if h.Text == "" {
			t.Fatalf("%q 的提示不该为空", c.msg)
		}
	}
	if h := classifyLinkError("完全看不懂的报错"); h != nil {
		t.Fatalf("认不出来的报错不该硬给提示: %+v", h)
	}
}
