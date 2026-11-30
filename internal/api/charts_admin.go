package api

import (
	"net/http"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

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
	chart, err := s.rank.CreateChart(model.RankChart{
		ID: body.ID, Name: body.Name, Provider: body.Provider, Engine: body.Engine,
		Kind: body.Kind, Period: body.Period, URLTemplate: body.URL,
		SourceID: body.SourceID, ChartKey: body.ChartKey,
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
