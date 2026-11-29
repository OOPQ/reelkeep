package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

func (s *Server) handleCharts(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "charts": []any{}})
		return
	}
	charts, err := s.rank.ListCharts()
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "charts": charts})
}

func (s *Server) handleChartFetch(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	var body struct {
		Period string `json:"period"`
		Pages  int    `json:"pages"`
		Limit  int    `json:"limit"`
	}
	_ = decodeJSON(r, &body)
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	snap, unchanged, err := s.rank.Fetch(ctx, id, rankpkg.Request{
		Period: body.Period, Pages: body.Pages, Limit: body.Limit,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unchanged": unchanged, "snapshot": snap})
}

func (s *Server) handleChartLatest(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	snap, ok, err := s.rank.Latest(id)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handleChartSnapshots(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	snaps, err := s.rank.Snapshots(id, limit)
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshots": snaps})
}

func (s *Server) handleChartImport(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	var body struct {
		Limit int `json:"limit"`
	}
	_ = decodeJSON(r, &body)
	if body.Limit <= 0 || body.Limit > 200 {
		body.Limit = 20
	}
	snap, ok, err := s.rank.Latest(id)
	if err != nil || !ok {
		bad(w, "榜单还没有快照")
		return
	}
	if snap.Status != "ok" {
		bad(w, "最近一次榜单抓取失败，先重新抓取")
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	rows := make([]model.Row, 0, body.Limit)
	for i, e := range snap.Entries {
		if i >= body.Limit {
			break
		}
		provider, native, ok := identity.ParseToken(e.Token)
		if !ok {
			continue
		}
		rows = append(rows, model.Row{
			Token: e.Token, UID: e.UID, Status: "new", Engine: "ytdlp", Origin: "provider",
			Source: provider, SourceID: native, Site: identity.Label(provider),
			Title: e.Title, URL: e.PageURL, PageURL: e.PageURL,
			DownloadKind: "ytdlp", Rank: strconv.Itoa(e.Rank),
			FirstSeen: now, LastSeen: now, Extra: e.Extra,
		})
	}
	if len(rows) == 0 {
		bad(w, "榜单没有可导入条目")
		return
	}
	added, updated, skipped, tokens, err := s.applyScrape(rows, true)
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "added": added, "updated": updated, "skipped": skipped,
		"tokens": tokens, "snapshot": snap.ID,
	})
}

func (s *Server) handleChartDiff(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	to, _ := strconv.ParseInt(r.URL.Query().Get("to"), 10, 64)
	diff, err := s.rank.Diff(id, from, to)
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "diff": diff})
}
