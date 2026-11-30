package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/store"
)

type fakeURLSource struct {
	token    string
	newURL   string
	tokenFor func(string) string
}

func (f *fakeURLSource) ID() string             { return "fake" }
func (f *fakeURLSource) Capabilities() []string { return []string{"scrape", "download"} }
func (f *fakeURLSource) Scrape(ctx context.Context, req source.ScrapeRequest, emit func(model.Row) error) error {
	return nil
}
func (f *fakeURLSource) HealthCheck(ctx context.Context) error { return nil }
func (f *fakeURLSource) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	token := f.token
	if f.tokenFor != nil {
		token = f.tokenFor(rawURL)
	}
	return model.Row{
		Token: token, Source: "fake", SourceID: strings.TrimPrefix(token, "fake@"), URL: f.newURL,
		PageURL: rawURL, Title: "Fake Video", Status: "new",
	}, nil
}
func (f *fakeURLSource) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	return source.DownloadSpec{URL: r.URL, Mode: "http", Headers: map[string]string{}}, nil
}

func newP2Server(t *testing.T, fs *fakeURLSource, rows []model.Row) (*Server, *store.Store, *httptest.Server) {
	t.Helper()
	paths := config.ForRoot(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(paths.Database)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) > 0 {
		if err := st.UpsertRows(rows); err != nil {
			t.Fatal(err)
		}
	}
	reg := source.EmptyRegistry()
	reg.Add(source.Manifest{
		Key: "fake", Name: "Fake", Origin: "imported",
		Capabilities: []string{"scrape", "download"},
	}, fs)
	reg.Register("fake", func() source.Source { return fs })
	srv := New(paths, st, reg, nil, nil, config.Settings{Concurrent: 1}, nil)
	if err := srv.Boot(); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		_ = st.Close()
	})
	return srv, st, ts
}

func waitJob(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.jobMu.Lock()
		j := s.job
		running := j != nil && j.isRunning()
		s.jobMu.Unlock()
		if !running {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("抓取任务超时")
}

func TestCoverHostCircuit(t *testing.T) {
	s := &Server{}
	if !s.coverHostAllowed("bad.example") {
		t.Fatal("新 host 应允许")
	}
	for i := 0; i < 3; i++ {
		s.coverHostResult("bad.example", false)
	}
	if s.coverHostAllowed("bad.example") {
		t.Fatal("连续失败后应熔断")
	}
	s.coverHostResult("good.example", true)
	if !s.coverHostAllowed("good.example") {
		t.Fatal("成功 host 不应熔断")
	}
}

func TestCoverMissingReturnsPlaceholderImmediately(t *testing.T) {
	fs := &fakeURLSource{token: "fake@1", newURL: ""}
	_, _, ts := newP2Server(t, fs, []model.Row{{
		Token: "fake@cover", Status: "new", CoverURL: "https://example.com/cover.jpg",
	}})
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	start := time.Now()
	resp, err := client.Get(ts.URL + "/api/cover?token=fake%40cover&full=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Cover-Placeholder") != "1" {
		t.Fatalf("缺封面应返回占位图: %d %q", resp.StatusCode, resp.Header.Get("X-Cover-Placeholder"))
	}
	if time.Since(start) > time.Second {
		t.Fatalf("缺封面不应同步下载阻塞: %v", time.Since(start))
	}
}

func TestProbeLinkMedia(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1234")
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	s := &Server{reg: source.EmptyRegistry()}
	target := linkTarget{URL: upstream.URL, Source: "fake"}
	probed, online, size, contentType, mode, ranges, errText := s.probeLinkMedia(context.Background(), target, model.Row{URL: upstream.URL})
	if !probed || !online || size != 1234 || contentType != "video/mp4" || mode != "http" || !ranges || errText != "" {
		t.Fatalf("预检结果不对: probed=%v online=%v size=%d type=%q mode=%q ranges=%v err=%q", probed, online, size, contentType, mode, ranges, errText)
	}
}

func TestLinkPreviewDoesNotWriteAndMarksDuplicate(t *testing.T) {
	fs := &fakeURLSource{
		newURL: "",
		tokenFor: func(raw string) string {
			return "fake@" + strings.TrimPrefix(raw, "https://example.com/v/")
		},
	}
	s, st, ts := newP2Server(t, fs, []model.Row{{
		Token: "fake@1", Source: "fake", Status: "done", PageURL: "https://example.com/v/1",
	}})
	b, _ := json.Marshal(map[string]any{
		"source": "fake",
		"urls":   []string{"https://example.com/v/1", "https://example.com/v/2"},
	})
	resp, err := http.Post(ts.URL+"/api/linkgrabber/preview", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		OK    bool              `json:"ok"`
		Items []linkPreviewItem `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if !out.OK || len(out.Items) != 2 {
		t.Fatalf("预览返回不对: %+v", out)
	}
	if !out.Items[0].Duplicate || out.Items[0].DuplicateToken != "fake@1" {
		t.Fatalf("已有链接应标重复: %+v", out.Items[0])
	}
	if out.Items[1].Duplicate {
		t.Fatalf("新链接不应标重复: %+v", out.Items[1])
	}
	if out.Items[0].ID == 0 || out.Items[1].ID == 0 {
		t.Fatalf("候选应持久化并返回 id: %+v", out.Items)
	}
	rows, err := st.LoadRows()
	if err != nil || len(rows) != 1 {
		t.Fatalf("预览不应写台账: rows=%d err=%v", len(rows), err)
	}
	resp, err = http.Get(ts.URL + "/api/linkgrabber")
	if err != nil {
		t.Fatal(err)
	}
	var inbox struct {
		Items []model.LinkCandidate `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&inbox)
	_ = resp.Body.Close()
	if len(inbox.Items) != 2 {
		t.Fatalf("收件箱应有 2 条: %+v", inbox.Items)
	}
	// 提交其中一条后，候选状态应随抓取任务回写。
	b, _ = json.Marshal(map[string]any{"source": "fake", "urls": []string{"https://example.com/v/2"}})
	resp, err = http.Post(ts.URL+"/api/scrape", "application/json", bytes.NewReader(b))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("提交候选失败: %v", err)
	}
	_ = resp.Body.Close()
	waitJob(t, s)
	resp, err = http.Get(ts.URL + "/api/inbox")
	if err != nil {
		t.Fatal(err)
	}
	inbox = struct {
		Items []model.LinkCandidate `json:"items"`
	}{}
	_ = json.NewDecoder(resp.Body).Decode(&inbox)
	_ = resp.Body.Close()
	pending := 0
	for _, it := range inbox.Items {
		if it.Status == "pending" && it.HasRow {
			pending++
		}
	}
	if pending != 1 {
		t.Fatalf("提交后应有一条待入库项带行: %+v", inbox.Items)
	}
	applyAllInbox(t, st, ts)
	_ = s
}

func TestScrapeByURL(t *testing.T) {
	fs := &fakeURLSource{token: "fake@9", newURL: "https://cdn.example.com/v.mp4"}
	s, st, ts := newP2Server(t, fs, nil)
	b, _ := json.Marshal(map[string]any{"source": "fake", "url": "https://example.com/v/9"})
	resp, err := http.Post(ts.URL+"/api/scrape", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if out["ok"] != true {
		t.Fatalf("链接抓取没有启动: %v", out)
	}
	waitJob(t, s)
	applyAllInbox(t, st, ts)
	row, ok, err := st.GetRow("fake@9")
	if err != nil || !ok {
		t.Fatalf("没有入库: %v", err)
	}
	if row.URL != "https://cdn.example.com/v.mp4" || row.PageURL != "https://example.com/v/9" {
		t.Fatalf("入库内容不对: %+v", row)
	}
}

func TestScrapeMultipleURLs(t *testing.T) {
	fs := &fakeURLSource{
		token:  "fake@9",
		newURL: "https://cdn.example.com/v.mp4",
		tokenFor: func(raw string) string {
			return "fake@" + strings.TrimPrefix(raw, "https://example.com/v/")
		},
	}
	s, st, ts := newP2Server(t, fs, nil)
	b, _ := json.Marshal(map[string]any{
		"source": "fake",
		"urls":   []string{"https://example.com/v/1", "https://example.com/v/2", "https://example.com/v/3"},
	})
	resp, err := http.Post(ts.URL+"/api/scrape", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if out["ok"] != true {
		t.Fatalf("批量链接抓取没有启动: %v", out)
	}
	waitJob(t, s)
	applyAllInbox(t, st, ts)
	rows, err := st.LoadRows()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("批量链接应入库 3 条，实际 %d: %+v", len(rows), rows)
	}
	for _, token := range []string{"fake@1", "fake@2", "fake@3"} {
		if _, ok, err := st.GetRow(token); err != nil || !ok {
			t.Fatalf("缺少 %s: %v", token, err)
		}
	}
}

func TestRefreshURL(t *testing.T) {
	fs := &fakeURLSource{token: "fake@9", newURL: "https://cdn.example.com/new.mp4"}
	row := model.Row{
		Token: "fake@9", Status: "new", Source: "fake", SourceID: "9",
		URL: "https://cdn.example.com/old.mp4", PageURL: "https://example.com/v/9", Title: "Fake",
	}
	_, st, ts := newP2Server(t, fs, []model.Row{row})
	b, _ := json.Marshal(map[string]any{"tokens": []string{"fake@9"}})
	resp, err := http.Post(ts.URL+"/api/refresh-url", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if out["ok"] != true || int(out["refreshed"].(float64)) != 1 {
		t.Fatalf("刷新失败: %v", out)
	}
	got, ok, err := st.GetRow("fake@9")
	if err != nil || !ok || got.URL != "https://cdn.example.com/new.mp4" {
		t.Fatalf("地址没有更新: %+v %v", got, err)
	}
}
