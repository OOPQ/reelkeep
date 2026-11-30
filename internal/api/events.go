package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/jsonx"
)

func (s *Server) handleDownloadInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "download": s.downloadInfo()})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	s.mu.RLock()
	rev := s.rev
	s.mu.RUnlock()
	fmt.Fprintf(w, "retry: 2000\n\nevent: hello\ndata: {\"rev\":%d}\n\n", rev)
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleScrapeDiagnostics(w http.ResponseWriter, r *http.Request) {
	items := []any{}
	base := filepath.Join(s.paths.Diagnostics, "scrape")
	entries, err := os.ReadDir(base)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			b, err := os.ReadFile(filepath.Join(base, e.Name(), "meta.json"))
			if err != nil {
				continue
			}
			var m any
			if jsonx.Unmarshal(b, &m) == nil {
				items = append(items, m)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleDiagnosticsFile(w http.ResponseWriter, r *http.Request) {
	run := r.URL.Query().Get("run")
	name := r.URL.Query().Get("name")
	if !validRunName(run) || !validDiagName(name) {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	base := filepath.Join(s.paths.Diagnostics, "scrape")
	p := filepath.Join(base, run, name)
	if !inside(base, p) {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	ct := "text/plain; charset=utf-8"
	switch {
	case strings.HasSuffix(name, ".json"):
		ct = "application/json; charset=utf-8"
	case strings.HasSuffix(name, ".csv"):
		ct = "text/csv; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}
