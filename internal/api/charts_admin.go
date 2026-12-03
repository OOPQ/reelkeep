package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

// inferAutoChart 让只填 URL 的入口自动决定榜单引擎；显式指定 provider/engine 时保持兼容。
func inferAutoChart(provider, engine, kind, period, rawURL string) (string, string, string, string) {
	if strings.TrimSpace(provider) != "" && !strings.EqualFold(provider, "auto") && strings.TrimSpace(engine) != "" {
		return provider, engine, kind, period
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	host := ""
	if err == nil {
		host = strings.ToLower(u.Hostname())
	}
	if host == "bilibili.com" || strings.HasSuffix(host, ".bilibili.com") || host == "b23.tv" {
		path := ""
		query := ""
		if u != nil {
			path = strings.ToLower(u.Path)
			query = strings.ToLower(u.RawQuery)
		}
		rank := strings.Contains(path, "/ranking") || strings.Contains(path, "/v/popular/rank") || host == "api.bilibili.com"
		if rank {
			if period == "" {
				if strings.Contains(query, "type=origin") || strings.Contains(path, "origin") {
					period = "origin"
				} else {
					period = "all"
				}
			}
			if kind == "" {
				kind = "numeric"
			}
			return "bilibili", "bilibili", kind, period
		}
	}
	if kind == "" {
		kind = "latest"
	}
	return "ytdlp", "ytdlp", kind, ""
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
		SourceID string `json:"sourceId"`
		ChartKey string `json:"chartKey"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	provider, engine, kind, period := inferAutoChart(body.Provider, body.Engine, body.Kind, body.Period, body.URL)
	urlTemplate := body.URL
	if engine == "bilibili" {
		urlTemplate = ""
	}
	chart, err := s.rank.CreateChart(model.RankChart{
		ID: body.ID, Name: body.Name, Provider: provider, Engine: engine,
		Kind: kind, Period: period, URLTemplate: urlTemplate,
		SourceID: body.SourceID, ChartKey: body.ChartKey,
	})
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chart": chart})
}

func (s *Server) handleChartFavorite(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		Favorite *bool `json:"favorite"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Favorite == nil {
		bad(w, "favorite 必填")
		return
	}
	chart, ok, err := s.rank.SetFavorite(r.PathValue("id"), *body.Favorite)
	if err != nil || !ok {
		bad(w, "榜单不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chart": chart})
}

func (s *Server) handleChartTest(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		Name     string `json:"name"`
		Provider string `json:"provider"`
		Engine   string `json:"engine"`
		Kind     string `json:"kind"`
		Period   string `json:"period"`
		URL      string `json:"url"`
		SourceID string `json:"sourceId"`
		ChartKey string `json:"chartKey"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	engine := strings.ToLower(strings.TrimSpace(body.Engine))
	if engine == "" || strings.EqualFold(strings.TrimSpace(body.Provider), "auto") {
		_, engine, _, _ = inferAutoChart(body.Provider, body.Engine, body.Kind, body.Period, body.URL)
	}
	if engine != "bilibili" && engine != "ytdlp" {
		bad(w, "自定义榜单测试只支持 Bilibili 或 yt-dlp 榜单")
		return
	}
	provider, engine, kind, period := inferAutoChart(body.Provider, engine, body.Kind, body.Period, body.URL)
	urlTemplate := body.URL
	if engine == "bilibili" {
		urlTemplate = ""
	}
	chart, err := s.rank.PrepareChart(model.RankChart{
		Name: body.Name, Provider: provider, Engine: engine,
		Kind: kind, Period: period, URLTemplate: urlTemplate,
		SourceID: body.SourceID, ChartKey: body.ChartKey,
	})
	if err != nil {
		bad(w, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	entries, err := s.rank.Probe(ctx, chart, 5)
	if err != nil {
		bad(w, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]any{
			"rank": e.Rank, "title": e.Title, "token": e.Token,
			"pageUrl": e.PageURL, "coverUrl": e.CoverURL,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entries": out, "total": len(out)})
}

func (s *Server) handleChartAuto(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	chart, ok, err := s.rank.SetAutoMode(r.PathValue("id"), body.Mode)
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

func (s *Server) handleChartRestore(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	ok, err := s.rank.Restore(id)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if !ok {
		bad(w, "榜单不存在或未被删除")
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
		badJSON(w)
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
