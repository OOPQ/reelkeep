package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMaintenanceOverviewEndpoint(t *testing.T) {
	s, ts := newP3Server(t)
	media := filepath.Join(s.paths.Content, "overview-sample.mp4")
	if err := os.WriteFile(media, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.importProjectFiles(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Scan(true); err != nil {
		t.Fatal(err)
	}

	out := getJSON(t, ts, "/api/maintenance/overview")
	if out["ok"] != true {
		t.Fatalf("overview = %v", out)
	}
	overview, _ := out["overview"].(map[string]any)
	if overview == nil {
		t.Fatalf("missing overview: %v", out)
	}
	disk, _ := overview["disk"].(map[string]any)
	if disk == nil || disk["mediaBytes"].(float64) < 10 {
		t.Fatalf("disk = %v", disk)
	}
	library, _ := overview["library"].(map[string]any)
	if library == nil || library["total"].(float64) != 1 {
		t.Fatalf("library = %v", library)
	}
	for _, key := range []string{"dedupe", "health", "transcode", "backups", "audit", "reclaimableBytes"} {
		if _, ok := overview[key]; !ok {
			t.Fatalf("overview 缺少 %s", key)
		}
	}
}

func TestStructuredLogsAndDiagnostics(t *testing.T) {
	s, ts := newP3Server(t)
	s.logbuf.AddEntry(LogEntry{Level: "error", Kind: "test", Message: "boom", RequestID: "req-1"})
	s.logbuf.AddEntry(LogEntry{Level: "info", Kind: "test", Message: "ok"})

	out := getJSON(t, ts, "/api/logs?level=error")
	entries, _ := out["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("error logs = %v", out)
	}
	first, _ := entries[0].(map[string]any)
	if first["message"] != "boom" || first["requestId"] != "req-1" {
		t.Fatalf("log = %v", first)
	}

	diag := getJSON(t, ts, "/api/diagnostics")
	if diag["ok"] != true {
		t.Fatalf("diagnostics = %v", diag)
	}
	app, _ := diag["app"].(map[string]any)
	if app == nil || app["schemaVersion"] == nil {
		t.Fatalf("app = %v", app)
	}
	if diag["project"] == nil || diag["metrics"] == nil || diag["logs"] == nil {
		t.Fatalf("diagnostics 字段缺失: %v", diag)
	}

	resp, err := http.Get(ts.URL + "/api/diagnostics/export")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "reelkeep-diagnostics.json") {
		t.Fatalf("export header = %q", resp.Header.Get("Content-Disposition"))
	}
}

func TestTaskEventsStream(t *testing.T) {
	s, ts := newP3Server(t)
	s.jobMu.Lock()
	s.job = &scrapeJob{Source: "test", Rank: "url", Running: true, Started: time.Now(), Phase: "details", Done: 1, Total: 3}
	s.jobMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/tasks/events?active=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("content-type = %q", resp.Header.Get("Content-Type"))
	}
	scanner := bufio.NewScanner(resp.Body)
	var event, data string
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			event = strings.TrimPrefix(line, "event: ")
		}
		if strings.HasPrefix(line, "data: ") {
			data = strings.TrimPrefix(line, "data: ")
			break
		}
	}
	if event != "tasks" || data == "" {
		t.Fatalf("event=%q data=%q", event, data)
	}
	var payload TasksPayload
	if err := json.Unmarshal([]byte(data), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Active != 1 || len(payload.Tasks) != 1 || payload.Tasks[0].Kind != "scrape" {
		t.Fatalf("payload = %+v", payload)
	}
}

type TasksPayload struct {
	Active int            `json:"active"`
	Tasks  []TaskJSONView `json:"tasks"`
}

type TaskJSONView struct {
	Kind string `json:"kind"`
}
