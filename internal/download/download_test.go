package download

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/store"
)

func newTestManager(t *testing.T, reg *source.Registry, rows ...model.Row) (*Manager, *store.Store, config.Paths) {
	t.Helper()
	paths := config.ForRoot(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	// 隔离外部工具：测试用假 mp4 不应触发自动封面，否则本机装了 ffmpeg 时
	// 会去解析无效文件并让 TempDir 清理失败。
	t.Setenv("PATH", "")
	t.Setenv("REELKEEP_TOOL_DIR", filepath.Join(paths.Root, "tools"))
	st, err := store.Open(paths.Database)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) > 0 {
		if err := st.UpsertRows(rows); err != nil {
			t.Fatal(err)
		}
	}
	m := NewManager(paths, st, reg, func(string) string { return "" }, nil, nil,
		func(kind, msg string) { t.Logf("[%s] %s", kind, msg) })
	m.SetSettings(Settings{Concurrent: 1})
	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		m.Stop()
		cancel()
		_ = st.Close()
	})
	return m, st, paths
}

// workAndFinal 返回测试任务的下载工作文件、.part 与发布后的成品路径。
func workAndFinal(content string, t model.DownloadTask) (work, part, final string) {
	uid := taskUID(t)
	work, part = medialayout.WorkPath(content, uid)
	display := t.Name
	if display == "" {
		display = uid
	}
	final = filepath.Join(content, medialayout.FileName(sourceKey(t.Source), display))
	return work, part, final
}

func waitState(t *testing.T, m *Manager, token, want string, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		for _, it := range m.Info().Items {
			if it.Token == token && it.State == want {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s 没有进入状态 %s（当前 %+v）", token, want, m.Info().Items)
}

func TestHTTPResume(t *testing.T) {
	content := bytes.Repeat([]byte("0123456789abcdef"), 128*1024) // 2MB
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		http.ServeContent(w, r, "a.mp4", time.Now(), bytes.NewReader(content))
	}))
	defer srv.Close()

	row := model.Row{Token: "t1", Status: "new", Source: "demo", URL: srv.URL + "/a.mp4"}
	m, st, paths := newTestManager(t, source.EmptyRegistry(), row)

	// 预置半个文件，验证续传
	_, part, final := workAndFinal(paths.Content, model.DownloadTask{Token: "t1", Source: "demo"})
	if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(part, content[:len(content)/2], 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := m.Enqueue(model.DownloadTask{
		Token: "t1", Source: "demo", URL: row.URL, Mode: "http", State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "t1", "done", 20*time.Second)

	got, err := os.ReadFile(final)
	if err != nil {
		t.Fatalf("没有产出文件: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("文件内容不一致：%d vs %d", len(got), len(content))
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal(".part 应已改名")
	}
	saved, ok, err := st.GetRow("t1")
	if err != nil || !ok || saved.FileSize != fmt.Sprint(len(content)) || saved.FileAddedAt == "" {
		t.Fatalf("下载完成应回填文件大小/入库时间 %d，实际 %+v %v", len(content), saved, err)
	}
	sawRange := false
	for _, r := range ranges {
		if r != "" {
			sawRange = true
		}
	}
	if !sawRange {
		t.Fatalf("续传时应发送 Range，实际请求头: %v", ranges)
	}
}

// fakeSource 用来验证 410 刷新。
type fakeSource struct {
	refreshURL string
	refreshes  int
}

func (f *fakeSource) ID() string             { return "fake" }
func (f *fakeSource) Capabilities() []string { return []string{"download"} }
func (f *fakeSource) Scrape(ctx context.Context, req source.ScrapeRequest, emit func(model.Row) error) error {
	return nil
}
func (f *fakeSource) HealthCheck(ctx context.Context) error { return nil }
func (f *fakeSource) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	return source.DownloadSpec{URL: f.refreshURL, Mode: "http", Headers: map[string]string{}, RefreshOn410: true}, nil
}
func (f *fakeSource) Refresh(ctx context.Context, r model.Row) (model.Row, error) {
	f.refreshes++
	r.URL = f.refreshURL
	return r, nil
}

func TestRefreshOn410(t *testing.T) {
	content := []byte("fresh-content")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			http.Error(w, "gone", http.StatusGone)
			return
		}
		_, _ = w.Write(content)
	}))
	defer srv.Close()

	fs := &fakeSource{refreshURL: srv.URL + "/good"}
	reg := source.EmptyRegistry()
	reg.Add(source.Manifest{Key: "fake", Name: "Fake", Origin: "imported", Capabilities: []string{"download"}}, fs)

	row := model.Row{Token: "t2", Status: "new", Source: "fake", URL: srv.URL + "/bad"}
	m, _, paths := newTestManager(t, reg, row)
	if _, err := m.Enqueue(model.DownloadTask{
		Token: "t2", Source: "fake", URL: srv.URL + "/bad", Mode: "http",
		RefreshOn410: true, State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "t2", "done", 20*time.Second)
	if fs.refreshes == 0 {
		t.Fatal("410 之后应调用源刷新")
	}
	_, _, final := workAndFinal(paths.Content, model.DownloadTask{Token: "t2", Source: "fake"})
	got, err := os.ReadFile(final)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("刷新后的文件不对: %v %q", err, got)
	}
}

func TestRefreshOnNonMedia(t *testing.T) {
	content := []byte("video-content")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<!DOCTYPE html><html><body>player page</body></html>")
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write(content)
	}))
	defer srv.Close()

	fs := &fakeSource{refreshURL: srv.URL + "/good"}
	reg := source.EmptyRegistry()
	reg.Add(source.Manifest{Key: "fake", Name: "Fake", Origin: "imported", Capabilities: []string{"download"}}, fs)

	row := model.Row{Token: "t3", Status: "new", Source: "fake", URL: srv.URL + "/bad"}
	m, _, paths := newTestManager(t, reg, row)
	if _, err := m.Enqueue(model.DownloadTask{
		Token: "t3", Source: "fake", URL: srv.URL + "/bad", Mode: "http", State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "t3", "done", 20*time.Second)
	if fs.refreshes != 1 {
		t.Fatalf("非媒体响应应刷新一次，实际 %d", fs.refreshes)
	}
	_, _, final := workAndFinal(paths.Content, model.DownloadTask{Token: "t3", Source: "fake"})
	got, err := os.ReadFile(final)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("刷新后的文件不对: %v %q", err, got)
	}
}

func TestCancelRemovesPart(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		w.WriteHeader(200)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)

	row := model.Row{Token: "t3", Status: "new", Source: "demo", URL: srv.URL + "/slow"}
	m, _, paths := newTestManager(t, source.EmptyRegistry(), row)
	if _, err := m.Enqueue(model.DownloadTask{
		Token: "t3", Source: "demo", URL: row.URL, Mode: "http", State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "t3", "downloading", 10*time.Second)
	if n := m.Cancel([]string{"t3"}); n != 1 {
		t.Fatalf("应取消 1 条，实际 %d", n)
	}
	for _, item := range m.Info().Items {
		if item.Token == "t3" {
			t.Fatal("取消后任务应从队列删除")
		}
	}
	_, part, _ := workAndFinal(paths.Content, model.DownloadTask{Token: "t3", Source: "demo"})
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(part); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(".part 应被删除")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestLegacyQueueMigration(t *testing.T) {
	paths := config.ForRoot(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(paths.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	legacy := `[{"token":"old1","url":"https://example.com/a.mp4","mode":"http","headers":{},"source":"demo","addedAt":"2026-11-01 10:00:00"}]`
	if err := os.WriteFile(filepath.Join(paths.DataDir, ".queue.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewManager(paths, st, source.EmptyRegistry(), func(string) string { return "" }, nil, nil,
		func(kind, msg string) { t.Logf("[%s] %s", kind, msg) })
	m.migrateLegacyQueue()
	tasks, err := st.LoadTasks()
	if err != nil || len(tasks) != 1 || tasks[0].Token != "old1" || tasks[0].State != "queued" {
		t.Fatalf("旧队列迁移失败: %+v %v", tasks, err)
	}
	if _, err := os.Stat(filepath.Join(paths.DataDir, ".queue.json.migrated")); err != nil {
		t.Fatalf("旧文件应改名为 .migrated: %v", err)
	}
}

func TestHTTPRejectsHTMLPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<!DOCTYPE html><html><body>player page</body></html>")
	}))
	defer srv.Close()

	row := model.Row{Token: "html1", Status: "new", Source: "demo", URL: srv.URL + "/watch"}
	m, _, paths := newTestManager(t, source.EmptyRegistry(), row)
	if _, err := m.Enqueue(model.DownloadTask{
		Token: "html1", Source: "demo", URL: row.URL, Mode: "http", State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "html1", "failed", 20*time.Second)

	var msg string
	for _, it := range m.Info().Items {
		if it.Token == "html1" {
			msg = it.Error
		}
	}
	if !strings.Contains(msg, "网页") {
		t.Fatalf("应提示返回的是网页而不是视频: %q", msg)
	}
	_, _, final := workAndFinal(paths.Content, model.DownloadTask{Token: "html1", Source: "demo"})
	if _, err := os.Stat(final); !os.IsNotExist(err) {
		t.Fatal("网页内容不应被存成 mp4")
	}
}

func TestNonMediaContentType(t *testing.T) {
	bad := []string{"text/html", "text/html; charset=utf-8", "application/json", "text/xml"}
	for _, ct := range bad {
		if !nonMediaContentType(ct) {
			t.Fatalf("%q 应判定为非媒体", ct)
		}
	}
	ok := []string{"", "video/mp4", "application/octet-stream", "application/vnd.apple.mpegurl", "text/plain", "audio/mpeg"}
	for _, ct := range ok {
		if nonMediaContentType(ct) {
			t.Fatalf("%q 不应判定为非媒体", ct)
		}
	}
}

func TestHTTPRejectsAdGif(t *testing.T) {
	gif := []byte("GIF89a" + strings.Repeat("\x00", 64))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 广告位常见：伪装成 octet-stream，其实是 GIF。
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(gif)
	}))
	defer srv.Close()

	row := model.Row{Token: "ad1", Status: "new", Source: "demo", URL: srv.URL + "/promo.mp4"}
	m, _, paths := newTestManager(t, source.EmptyRegistry(), row)
	if _, err := m.Enqueue(model.DownloadTask{
		Token: "ad1", Source: "demo", URL: row.URL, Mode: "http", State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "ad1", "failed", 20*time.Second)

	var msg string
	for _, it := range m.Info().Items {
		if it.Token == "ad1" {
			msg = it.Error
		}
	}
	if !strings.Contains(msg, "GIF") {
		t.Fatalf("应识别出广告 GIF: %q", msg)
	}
	_, _, final := workAndFinal(paths.Content, model.DownloadTask{Token: "ad1", Source: "demo"})
	if _, err := os.Stat(final); !os.IsNotExist(err) {
		t.Fatal("广告 GIF 不应被存成 mp4")
	}
}

func TestNonMediaMagic(t *testing.T) {
	cases := []struct {
		head []byte
		bad  bool
	}{
		{[]byte("GIF89a......"), true},
		{[]byte("GIF87a......"), true},
		{[]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A}, true},
		{[]byte{0xFF, 0xD8, 0xFF, 0xE0}, true},
		{[]byte("  <!DOCTYPE html><html>"), true},
		{[]byte("  <html><body>"), true},
		{[]byte(`{"data":1}`), true},
		// 真实的视频头不应误杀。
		{[]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}, false},
		{[]byte{0x1A, 0x45, 0xDF, 0xA3}, false},
		{[]byte("#EXTM3U\n"), false},
		{[]byte("FLV\x01"), false},
		{[]byte{0x47, 0x40, 0x11, 0x10}, false},
		{nil, false},
	}
	for _, c := range cases {
		if kind, bad := nonMediaMagic(c.head); bad != c.bad {
			t.Fatalf("nonMediaMagic(%q) = %q,%v，期望 bad=%v", c.head, kind, bad, c.bad)
		}
	}
}
