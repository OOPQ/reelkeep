package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

// writeScrapeDiag 落一轮诊断：result.csv / meta.json / progress.json / scrape.log。
func (s *Server) writeScrapeDiag(runID string, j *scrapeJob, rows []model.Row, status, errText string, added, updated, skipped int) {
	dir := filepath.Join(s.paths.Diagnostics, "scrape", runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	var b strings.Builder
	b.WriteString("\ufeff")
	writeCSVLine(&b, model.Header)
	for i := range rows {
		writeCSVLine(&b, rowStrings(&rows[i]))
	}
	if err := os.WriteFile(filepath.Join(dir, "result.csv"), []byte(b.String()), 0o644); err != nil {
		return
	}

	meta := map[string]any{
		"run": runID, "status": status, "source": j.Source, "rank": j.Rank,
		"count": len(rows), "added": added, "updated": updated, "skipped": skipped,
		"error": errText, "finishedAt": time.Now().Format("2006-01-02 15:04:05"),
		"files": []string{"result.csv", "progress.json", "scrape.log"},
		"url":   "/api/diagnostics/scrape/file?run=" + runID,
	}
	// 字段诊断单独落文件：选择器失效时能直接看出是哪一栏没提取到。
	j.mu.Lock()
	report := j.Report
	j.mu.Unlock()
	if report != nil {
		if snap := report.Snapshot(); snap != nil {
			if b, err := json.MarshalIndent(snap, "", "  "); err == nil {
				_ = os.WriteFile(filepath.Join(dir, "missing-fields.json"), b, 0o644)
				meta["files"] = append(meta["files"].([]string), "missing-fields.json")
				meta["emptyFields"] = snap["emptyFields"]
			}
		}
	}
	mb, _ := json.MarshalIndent(meta, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "meta.json"), mb, 0o644)

	j.mu.Lock()
	done, total := j.Done, j.Total
	logs := append([]string{}, j.Logs...)
	j.mu.Unlock()
	prog := map[string]any{
		"phase": "done", "done": done, "total": total,
		"elapsed": 0, "speed": 0, "eta": 0,
		"at": time.Now().Format("15:04:05"), "added": added, "updated": updated,
		"count": len(rows), "kind": "scrape", "error": errText,
	}
	pb, _ := json.MarshalIndent(prog, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "progress.json"), pb, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "scrape.log"), []byte(strings.Join(logs, "\n")), 0o644)
}
func sanitizeName(s string) string {
	if s == "" {
		return "all"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}
