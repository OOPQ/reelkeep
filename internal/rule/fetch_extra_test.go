package rule

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/netproxy"
)

func TestProfileByName(t *testing.T) {
	for _, name := range []string{"chrome", "firefox", "safari", "Chrome"} {
		if _, ok := profileByName(name); !ok {
			t.Errorf("profileByName(%q) 不认识", name)
		}
	}
	for _, name := range []string{"", "opera", "unknown"} {
		if _, ok := profileByName(name); ok {
			t.Errorf("profileByName(%q) 不应认识", name)
		}
	}
}

// TestRenderBrowser 用本机 Chrome/Edge 无头渲染一个本地页面。
// 默认跳过：无头浏览器在 CI/容器里依赖沙箱与显示环境，设 REELKEEP_BROWSER_TEST=1 才跑。
func TestRenderBrowser(t *testing.T) {
	if os.Getenv("REELKEEP_BROWSER_TEST") != "1" {
		t.Skip("设 REELKEEP_BROWSER_TEST=1 才跑浏览器渲染测试")
	}
	if findBrowser() == "" {
		t.Skip("本机没有 Chrome/Edge")
	}
	t.Setenv("REELKEEP_BROWSER_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><body><div id="app"></div>
<script>document.cookie='sid=abc; path=/';document.getElementById('app').textContent='rendered-by-js'</script></body></html>`)
	}))
	defer srv.Close()

	p := &Package{
		Schema: 1, ID: "demo", Name: "Demo", Version: "1.0.0",
		BaseURL: srv.URL, Capabilities: []string{"scrape"},
		Defaults: Defaults{Render: "browser", TimeoutSec: 40},
		List:     List{URL: "/", Item: "div", Fields: map[string]Field{"title": {Selector: "div"}}},
	}
	p.normalize()
	f, err := NewHTTPFetcher(p, func() netproxy.Config { return netproxy.NewConfig("none", "") })
	if err != nil {
		t.Fatal(err)
	}
	var sank string
	f.SetCookieSink(func(c string) { sank = c })
	defer func() {
		f.CloseBrowser()
		time.Sleep(800 * time.Millisecond) // 等浏览器释放 profile 文件，否则 t.TempDir 清理会报占用
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := f.Get(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("浏览器渲染失败: %v", err)
	}
	if !strings.Contains(sank, "sid=abc") {
		t.Fatalf("浏览器 Cookie 没有回灌: %q", sank)
	}
	if !strings.Contains(string(b), "rendered-by-js") {
		t.Fatalf("渲染结果里没有 JS 产物: %.200s", string(b))
	}
}
