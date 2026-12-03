package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	known := int64(-1)
	if q := r.URL.Query().Get("rowsRev"); q != "" {
		if v, err := strconv.ParseInt(q, 10, 64); err == nil {
			known = v
		}
	}

	s.mu.RLock()
	includeRows := known < 0 || known != s.rowsRev
	idx := s.index
	st := statsFrom(s.rows, idx, s.coverMissing, s.paths.LedgerCSV, s.paths.Content)
	rev, rowsRev := s.rev, s.rowsRev
	coverRev := s.coverRev
	previewRev := s.previewRev
	cfg := s.settings
	key := s.mediaKey
	proj := Project{
		Root:       s.paths.Root,
		Data:       s.paths.DataDir,
		Media:      s.paths.Content,
		Covers:     s.paths.Covers,
		Exists:     idx.Exists,
		VideoCount: len(idx.Files),
		Ledger:     s.paths.LedgerCSV,
		Database:   s.paths.Database,
	}
	var gb float64
	for _, f := range idx.Files {
		gb += float64(f.Size)
	}
	proj.DiskGB = round2(gb / (1 << 30))
	var rows []model.Row
	if includeRows {
		rows = make([]model.Row, len(s.rows))
		copy(rows, s.rows)
		s.populateRowCovers(rows)
		s.populateRowPreviews(rows)
	}
	s.mu.RUnlock()
	rows = s.attachTags(rows)

	mediaPort := s.mediaPort
	if mediaPort <= 0 {
		mediaPort = s.port
	}
	coverPort := s.coverPort
	if coverPort <= 0 {
		coverPort = s.port
	}
	payload := map[string]any{
		"ok":         true,
		"api":        APIVersion,
		"rev":        rev,
		"rowsRev":    rowsRev,
		"coverRev":   coverRev,
		"previewRev": previewRev,
		"stats":      st,
		"log":        s.logbuf.Last(40),
		"job":        s.jobInfo(),
		"chartJob":   s.chartJobInfo(),
		"download":   s.downloadInfo(),
		"project":    proj,
		"coverBase":  fmt.Sprintf("http://127.0.0.1:%d", coverPort),
		"settings": map[string]any{
			"proxy":                   cfg.Proxy,
			"proxyMode":               cfg.ProxyMode,
			"concurrent":              cfg.Concurrent,
			"ffmpegPath":              cfg.FFmpegPath,
			"ytDlpPath":               cfg.YtDlpPath,
			"ytDlpCookies":            cfg.YtDlpCookies,
			"ytDlpJsRuntime":          cfg.YtDlpJSRuntime,
			"ytDlpImpersonate":        cfg.YtDlpImpersonate,
			"ytDlpCookiesFromBrowser": cfg.YtDlpCookiesFromBrowser,
			"ytDlpQuality":            cfg.YtDlpQuality,
			"ytDlpSubtitles":          cfg.YtDlpSubtitles,
			"ytDlpSubtitleLangs":      cfg.YtDlpSubtitleLangs,
			"retryCount":              cfg.RetryCount,
			"retryDelay":              cfg.RetryDelay,
			"httpLimitKB":             cfg.HTTPLimitKB,
			"httpConnections":         cfg.HTTPConnections,
			"perSourceConcurrent":     cfg.PerSourceConcurrent,
			"playerVolume":            cfg.PlayerVolume,
			"playerMuted":             cfg.PlayerMuted,
			"playerPlayMode":          cfg.PlayerPlayMode,
			"czkawkaPath":             cfg.CzkawkaPath,
			"dedupeKeepPolicy":        cfg.DedupeKeepPolicy,
			"dedupeProtectedDirs":     cfg.DedupeProtectedDirs,
			"dedupeReferenceOnly":     cfg.DedupeReferenceOnly,
			"ytDlpHandoff":            cfg.YtdlpHandoffEnabled(),
		},
		"sources":       s.reg.Enabled(),
		"sourceCatalog": s.sourceCatalog(),
		"listSources":   s.reg.ListSources(),
		"media": map[string]any{
			"base": fmt.Sprintf("http://127.0.0.1:%d/media", mediaPort),
			"key":  key,
		},
		"resume":  nil,
		"metrics": s.metrics.snapshot(time.Since(s.started).Minutes()),
	}
	if pending, failed, err := s.st.CoverTaskCounts(); err == nil {
		payload["coverQueue"] = map[string]int{"pending": pending, "failed": failed}
	}
	if includeRows {
		payload["rows"] = rows
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleProject(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "project": s.project()})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	s.mu.RUnlock()

	var b strings.Builder
	b.WriteString("\ufeff") // UTF-8 BOM：Excel 打开中文不乱码，与旧版导出一致
	writeCSVLine(&b, model.Header)
	for i := range rows {
		writeCSVLine(&b, rowStrings(&rows[i]))
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="ledger.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, b.String())
}

func writeCSVLine(b *strings.Builder, vals []string) {
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.ReplaceAll(v, `"`, `""`))
		b.WriteByte('"')
	}
	b.WriteString("\r\n")
}

func rowStrings(r *model.Row) []string {
	// 前 35 列保持旧契约，uid 追加在末尾。新抓取行可能还没回读库，按同一算法兜底。
	uid := r.UID
	if uid == "" {
		uid = model.MediaUID(r.Source, r.SourceID, r.Token)
	}
	vals := append(r.Values(), uid)
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = fmt.Sprint(v)
	}
	return out
}
