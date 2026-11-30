package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	taskpkg "github.com/OOPQ/reelkeep/internal/task"
)

func getTasks(t *testing.T, s *Server, query string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/tasks"+query, nil)
	req.Host = "127.0.0.1:8791"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	return rec.Code, body
}

func TestTasksEmpty(t *testing.T) {
	s, _ := newP3Server(t)
	code, body := getTasks(t, s, "?active=1")
	if code != http.StatusOK || body["ok"] != true {
		t.Fatalf("code=%d body=%v", code, body)
	}
	items, ok := body["tasks"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("tasks 应为空数组，实际 %#v", body["tasks"])
	}
	if body["active"] != float64(0) {
		t.Fatalf("active = %v", body["active"])
	}
}

func TestTaskProjectionAndActiveFilter(t *testing.T) {
	s, _ := newP3Server(t)
	now := time.Now()

	s.jobMu.Lock()
	s.job = &scrapeJob{
		Source: "youtube", Rank: "url", Running: true, Started: now,
		Phase: "details", Done: 2, Total: 5,
	}
	s.jobMu.Unlock()

	s.setChartJob(chartJob{
		ChartID: "c1", ChartName: "频道", Phase: "covers", Running: true,
		CoversDone: 3, CoversTotal: 10, StartedAt: now.Format("2006-01-02 15:04:05"),
	})

	s.dedupeMu.Lock()
	s.dedupeJob = &dedupeJobState{Running: true, Phase: "扫描中", StartedAt: now.Format(time.RFC3339)}
	s.dedupeMu.Unlock()

	s.transcodeMu.Lock()
	s.transcode = &transcodeJob{
		Running: true, Tokens: []string{"t1"}, Done: 1, Total: 2, Preset: "compact720",
		State: "running", Progress: 50, StartedAt: now.Format("2006-01-02 15:04:05"),
	}
	s.transcodeMu.Unlock()

	s.tools.mu.Lock()
	s.tools.job = toolJob{Running: true, Tools: []string{"yt-dlp"}, Done: 10, Total: 100, Stage: "下载"}
	s.tools.mu.Unlock()

	code, body := getTasks(t, s, "?active=1")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if body["active"] != float64(5) {
		t.Fatalf("active = %v，期望 5", body["active"])
	}
	raw, _ := json.Marshal(body["tasks"])
	var tasks []taskpkg.Task
	if err := json.Unmarshal(raw, &tasks); err != nil {
		t.Fatal(err)
	}
	byKind := map[string]taskpkg.Task{}
	for _, task := range tasks {
		byKind[task.Kind] = task
	}
	for _, kind := range []string{"scrape", "chart", "dedupe", "transcode", "tools"} {
		if _, ok := byKind[kind]; !ok {
			t.Fatalf("缺少 %s 任务: %#v", kind, tasks)
		}
	}
	if byKind["scrape"].Progress.Percent != 40 {
		t.Fatalf("scrape percent = %v", byKind["scrape"].Progress.Percent)
	}
	if byKind["chart"].Progress.Percent != 30 {
		t.Fatalf("chart percent = %v", byKind["chart"].Progress.Percent)
	}
	if !byKind["dedupe"].Progress.Indeterminate {
		t.Fatal("查重应标记 indeterminate")
	}
	if len(byKind["transcode"].Actions) != 1 {
		t.Fatalf("transcode actions = %#v", byKind["transcode"].Actions)
	}
	if byKind["transcode"].Progress.Percent != 75 {
		t.Fatalf("transcode percent = %v", byKind["transcode"].Progress.Percent)
	}
	if byKind["transcode"].Meta["preset"] != "compact720" {
		t.Fatalf("transcode meta = %#v", byKind["transcode"].Meta)
	}
}

func TestTasksKindFilterAndStaleFinished(t *testing.T) {
	s, _ := newP3Server(t)
	s.setChartJob(chartJob{
		ChartID: "old", ChartName: "旧任务", Phase: "done", Running: false,
		FinishedAt: time.Now().Add(-time.Hour).Format("2006-01-02 15:04:05"),
	})

	_, body := getTasks(t, s, "?kind=chart")
	items, _ := body["tasks"].([]any)
	if len(items) != 0 {
		t.Fatalf("10 分钟前结束的任务不应默认返回: %#v", items)
	}

	_, body = getTasks(t, s, "?active=1&kind=chart")
	items, _ = body["tasks"].([]any)
	if len(items) != 0 {
		t.Fatalf("active 过滤不应返回旧任务: %#v", items)
	}
}
