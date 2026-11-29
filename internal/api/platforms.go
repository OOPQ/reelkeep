package api

import (
	"net/http"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
	platformpkg "github.com/OOPQ/reelkeep/internal/platform"
)

func (s *Server) platformInfos(q string) ([]platformpkg.Info, error) {
	installed, err := s.st.ListPlatformInstalls()
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	if s.rank != nil {
		if charts, err := s.rank.ListCharts(); err == nil {
			for _, c := range charts {
				counts[c.Chart.Provider]++
			}
		}
	}
	out := make([]platformpkg.Info, 0)
	for _, p := range platformpkg.Filter(q) {
		out = append(out, platformpkg.Info{
			Platform: p, Installed: installed[p.ID],
			Configured: installed[p.ID] || counts[p.ID] > 0,
			ChartCount: counts[p.ID],
		})
	}
	return out, nil
}

func (s *Server) handlePlatforms(w http.ResponseWriter, r *http.Request) {
	items, err := s.platformInfos(r.URL.Query().Get("q"))
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "platforms": items})
}

func (s *Server) handlePlatformInstall(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	p, ok := platformpkg.Find(r.PathValue("id"))
	if !ok {
		bad(w, "不支持的平台")
		return
	}
	existing, err := s.rank.ListCharts()
	if err != nil {
		bad(w, err.Error())
		return
	}
	byID := map[string]bool{}
	byURL := map[string]bool{}
	for _, c := range existing {
		byID[c.Chart.ID] = true
		if u := strings.TrimSpace(c.Chart.URLTemplate); u != "" {
			byURL[u] = true
		}
	}
	var defs []model.RankChart
	for _, dc := range p.DefaultCharts {
		if byID[dc.ID] || byURL[strings.TrimSpace(dc.URL)] {
			continue
		}
		defs = append(defs, model.RankChart{
			ID: dc.ID, Name: dc.Name, Provider: p.ID, Engine: p.Engine,
			Kind: dc.Kind, Period: dc.Period, URLTemplate: dc.URL, Enabled: true,
		})
	}
	if len(defs) > 0 {
		if err := s.rank.EnsureCharts(defs); err != nil {
			bad(w, err.Error())
			return
		}
	}
	if err := s.st.InstallPlatform(p.ID); err != nil {
		bad(w, err.Error())
		return
	}
	items, err := s.platformInfos("")
	if err != nil {
		bad(w, err.Error())
		return
	}
	var info *platformpkg.Info
	for i := range items {
		if items[i].ID == p.ID {
			info = &items[i]
			break
		}
	}
	charts, _ := s.rank.ListCharts()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "platform": info, "charts": charts})
}
