package netproxy

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestConfigModes(t *testing.T) {
	if cfg := NewConfig("", ""); cfg.Mode != "system" {
		t.Fatalf("空模式应跟随系统: %+v", cfg)
	}
	if cfg := NewConfig("none", "http://127.0.0.1:7890"); cfg.Mode != "none" {
		t.Fatalf("none 模式错误: %+v", cfg)
	}
	if cfg := NewConfig("manual", "127.0.0.1:7890"); cfg.Mode != "manual" || cfg.Manual != "127.0.0.1:7890" {
		t.Fatalf("manual 模式错误: %+v", cfg)
	}
}

func TestEffectiveProxyForManual(t *testing.T) {
	eff := NewConfig("manual", "http://127.0.0.1:7890").Effective()
	if !eff.Active() || eff.URLString() != "http://127.0.0.1:7890" {
		t.Fatalf("manual 代理没生效: %+v", eff)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/a", nil)
	pu, err := eff.ProxyFor(req)
	if err != nil || pu == nil || pu.Host != "127.0.0.1:7890" {
		t.Fatalf("ProxyFor 返回错误: %v %v", pu, err)
	}
	loop, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:8791/api/state", nil)
	if pu, _ := eff.ProxyFor(loop); pu != nil {
		t.Fatalf("回环地址应直连: %v", pu)
	}
}

func TestYtdlpArgsAndEnv(t *testing.T) {
	manual := NewConfig("manual", "http://127.0.0.1:7890").Effective()
	if args := manual.YtdlpArgs(); len(args) != 2 || args[0] != "--proxy" || args[1] != "http://127.0.0.1:7890" {
		t.Fatalf("manual yt-dlp 参数错误: %v", args)
	}
	if env := manual.Env(); env["https_proxy"] != "http://127.0.0.1:7890" {
		t.Fatalf("manual 环境变量错误: %v", env)
	}
	none := NewConfig("none", "").Effective()
	if args := none.YtdlpArgs(); len(args) != 2 || args[1] != "" {
		t.Fatalf("none 应显式传空代理: %v", args)
	}
	if env := none.Env(); env["https_proxy"] != "" || env["no_proxy"] != "" {
		t.Fatalf("none 应清空代理环境变量: %v", env)
	}
}

func TestNoProxyEnvNormalization(t *testing.T) {
	eff := Effective{
		Mode:    "system",
		HTTPS:   &url.URL{Scheme: "http", Host: "127.0.0.1:7890"},
		NoProxy: []string{"*zhihu.com", "<local>", "127.*", "*.local"},
	}
	env := eff.Env()["no_proxy"]
	for _, want := range []string{"zhihu.com", "127.", ".local", "localhost", "127.0.0.1"} {
		if !strings.Contains(env, want) {
			t.Fatalf("NO_PROXY 缺少 %q: %s", want, env)
		}
	}
	if strings.Contains(env, "<local>") || strings.Contains(env, "*zhihu") {
		t.Fatalf("NO_PROXY 没整理: %s", env)
	}
}

func TestNoProxyMatching(t *testing.T) {
	cases := []struct {
		pattern string
		host    string
		want    bool
	}{
		{"*.example.com", "a.example.com", true},
		{"example.com", "a.example.com", true},
		{"127.*", "127.0.0.1", true},
		{"localhost", "localhost", true},
		{"*.example.com", "example.com", false},
		{"<local>", "intranet", true},
		{"<local>", "intranet.local", false},
	}
	for _, tc := range cases {
		if got := matchNoProxy(tc.pattern, tc.host); got != tc.want {
			t.Errorf("matchNoProxy(%q,%q)=%v want %v", tc.pattern, tc.host, got, tc.want)
		}
	}
}

func TestParseWindowsServer(t *testing.T) {
	httpRaw, httpsRaw := parseWindowsServer("http=127.0.0.1:7890;https=127.0.0.1:7891")
	if httpRaw != "http://127.0.0.1:7890" || httpsRaw != "http://127.0.0.1:7891" {
		t.Fatalf("分协议代理解析错误: %q %q", httpRaw, httpsRaw)
	}
	httpRaw, httpsRaw = parseWindowsServer("socks=127.0.0.1:7891")
	if httpRaw != "socks5://127.0.0.1:7891" || httpsRaw != "socks5://127.0.0.1:7891" {
		t.Fatalf("socks 代理解析错误: %q %q", httpRaw, httpsRaw)
	}
}

func TestProxyForScheme(t *testing.T) {
	eff := Effective{
		Mode:  "system",
		HTTP:  &url.URL{Scheme: "http", Host: "127.0.0.1:7890"},
		HTTPS: &url.URL{Scheme: "http", Host: "127.0.0.1:7891"},
	}
	httpReq, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)
	httpsReq, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if pu, _ := eff.ProxyFor(httpReq); pu == nil || pu.Host != "127.0.0.1:7890" {
		t.Fatalf("HTTP 代理错误: %v", pu)
	}
	if pu, _ := eff.ProxyFor(httpsReq); pu == nil || pu.Host != "127.0.0.1:7891" {
		t.Fatalf("HTTPS 代理错误: %v", pu)
	}
}
