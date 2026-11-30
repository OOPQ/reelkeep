package api

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/store"
	taskpkg "github.com/OOPQ/reelkeep/internal/task"
)

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 100
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 {
		limit = v
	}
	var since time.Time
	if raw := strings.TrimSpace(q.Get("since")); raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			since = t
		}
	}
	entries := s.logbuf.Query(q.Get("level"), q.Get("kind"), limit, since)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entries": entries})
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.diagnosticsSnapshot(s.logbuf.Last(100)))
}

func (s *Server) handleDiagnosticsExport(w http.ResponseWriter, r *http.Request) {
	out := s.diagnosticsSnapshot(s.logbuf.Last(500))
	out["clientLog"] = s.logbuf.Query("", "client", 500, time.Time{})
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		internalError(w, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="reelkeep-diagnostics.json"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (s *Server) diagnosticsSnapshot(logs []LogEntry) map[string]any {
	s.mu.RLock()
	root, dataDir, mediaDir := s.paths.Root, s.paths.DataDir, s.paths.Content
	dbPath, logsDir := s.paths.Database, s.paths.Logs
	version, mediaPort, coverPort := s.version, s.mediaPort, s.coverPort
	s.mu.RUnlock()

	active := 0
	for _, task := range s.collectTasks() {
		if taskpkg.IsActive(task.State) {
			active++
		}
	}
	dbBytes := fileSize(dbPath)
	walBytes := fileSize(dbPath+"-wal") + fileSize(dbPath+"-shm")
	return map[string]any{
		"ok":          true,
		"generatedAt": time.Now().Format("2006-01-02 15:04:05"),
		"app": map[string]any{
			"version": version, "api": APIVersion, "schemaVersion": store.CurrentSchemaVersion(),
			"goos": runtime.GOOS, "goarch": runtime.GOARCH, "desktop": s.isDesktop(),
			"uptimeMinutes": round1(time.Since(s.started).Minutes()),
		},
		"project": map[string]any{
			"root": root, "data": dataDir, "media": mediaDir, "logs": logsDir,
		},
		"db": map[string]any{"path": dbPath, "bytes": dbBytes, "walBytes": walBytes},
		"media": map[string]any{
			"mediaPort": mediaPort, "coverPort": coverPort,
		},
		"tasks":   map[string]any{"active": active},
		"metrics": s.metrics.snapshot(time.Since(s.started).Minutes()),
		"logs":    logs,
	}
}
