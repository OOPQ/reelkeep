package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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

func (s *Server) handleChartCatalog(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	items := rankpkg.BilibiliCatalog()
	if s.reg != nil {
		for _, ls := range s.reg.ListSources() {
			if strings.TrimSpace(ls.ListURL) == "" {
				continue
			}
			items = append(items, rankpkg.CatalogFromListSource(ls.Key, ls.Name, ls.Provider, ls.ListURL))
		}
	}
	existing := map[string]bool{}
	existingURL := map[string]bool{}
	if charts, err := s.rank.ListCharts(); err == nil {
		for _, c := range charts {
			existing[c.Chart.ID] = true
			if u := strings.TrimSpace(c.Chart.URLTemplate); u != "" {
				existingURL[u] = true
			}
		}
	}
	for i := range items {
		items[i].Added = existing[items[i].ID] || existingURL[strings.TrimSpace(items[i].URL)]
	}
	items = rankpkg.FilterCatalog(items, r.URL.Query().Get("q"))
	if len(items) > 100 {
		items = items[:100]
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

// handleChartDiscover 在线发现「本地还没有」的频道：目前用 yt-dlp 搜索 YouTube，
// 从视频结果里提取频道 URL。B 站分区榜是静态枚举，不需要远程搜索。
func (s *Server) handleChartDiscover(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	platform := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("platform")))
	if platform != "" && platform != "youtube" {
		bad(w, "暂只支持在线搜索 YouTube 频道")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		bad(w, "搜索词不能为空")
		return
	}
	client := s.ytClient()
	if client == nil || !client.Available() {
		bad(w, "yt-dlp 未安装，无法在线发现频道")
		return
	}
	limit := 12
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	// yt-dlp 的 URL 校验只接受 http/https，用 YouTube 搜索结果页而不是 ytsearch:。
	searchURL := "https://www.youtube.com/results?search_query=" + url.QueryEscape(q)
	infos, err := client.List(ctx, searchURL, limit*2)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	items := rankpkg.YouTubeChannelCatalog(infos, limit)
	existing := map[string]bool{}
	if charts, err := s.rank.ListCharts(); err == nil {
		for _, c := range charts {
			existing[c.Chart.ID] = true
		}
	}
	for i := range items {
		items[i].Added = existing[items[i].ID]
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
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
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	snap, total, ok, err := s.rank.LatestPage(id, offset, limit)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": nil, "total": 0})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "snapshot": snap, "total": total, "offset": maxInt(offset, 0), "limit": limit,
	})
}

func (s *Server) handleChartCreate(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Provider string `json:"provider"`
		Engine   string `json:"engine"`
		Kind     string `json:"kind"`
		Period   string `json:"period"`
		URL      string `json:"url"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	chart, err := s.rank.CreateChart(model.RankChart{
		ID: body.ID, Name: body.Name, Provider: body.Provider, Engine: body.Engine,
		Kind: body.Kind, Period: body.Period, URLTemplate: body.URL,
	})
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chart": chart})
}

func (s *Server) handleChartToggle(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Enabled == nil {
		bad(w, "enabled 必填")
		return
	}
	chart, ok, err := s.rank.SetEnabled(r.PathValue("id"), *body.Enabled)
	if err != nil || !ok {
		bad(w, "榜单不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chart": chart})
}

func (s *Server) handleChartDelete(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	purge := r.URL.Query().Get("purge") == "1" || r.URL.Query().Get("purge") == "true"
	id := r.PathValue("id")
	if id == "" {
		id = strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/charts/"), "/")
	}
	ok, err := s.rank.Delete(id, purge)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if !ok {
		bad(w, "榜单不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleChartClear(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	if err := s.rank.ClearSnapshots(r.PathValue("id")); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleChartRename(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	ok, err := s.rank.Rename(r.PathValue("id"), body.Name)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if !ok {
		bad(w, "榜单不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleChartInbox(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Token == "" {
		bad(w, "token 必填")
		return
	}
	id := r.PathValue("id")
	entry, ok, err := s.rank.Entry(id, body.Token)
	if err != nil || !ok {
		bad(w, "榜单里没有这个条目")
		return
	}
	provider, _, _ := identity.ParseToken(entry.Token)
	saved, err := s.st.UpsertLinkCandidates([]model.LinkCandidate{{
		BatchID: "chart:" + id, URL: entry.PageURL, PageURL: entry.PageURL,
		Source: provider, Title: entry.Title, Token: entry.Token, UID: entry.UID,
		Status: "pending",
	}})
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": saved})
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
