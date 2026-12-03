package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	platformpkg "github.com/OOPQ/reelkeep/internal/platform"
)

// platformCatalog 在精选目录基础上合并当前 yt-dlp 的全部 extractor。
// 结果缓存 10 分钟，避免每次搜索都启动 yt-dlp --list-extractors。
func (s *Server) platformCatalog(ctx context.Context) []platformpkg.Platform {
	s.platformMu.Lock()
	defer s.platformMu.Unlock()
	if len(s.platformList) > 0 && time.Since(s.platformAt) < 10*time.Minute {
		return s.platformList
	}
	curated := platformpkg.Catalog()
	var names []string
	if c := s.ytClient(); c != nil && c.Available() {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		got, err := c.Extractors(cctx)
		cancel()
		if err != nil {
			s.logbuf.Add("platform", "枚举 yt-dlp 站点失败: "+err.Error())
		} else {
			names = got
		}
	}
	if len(names) == 0 && len(s.platformList) > 0 {
		return s.platformList
	}
	s.platformList = platformpkg.Merge(curated, names)
	s.platformAt = time.Now()
	return s.platformList
}

func (s *Server) platformInfos(ctx context.Context, q string, offset, limit int, installedOnly bool, mode string) ([]platformpkg.Info, int, error) {
	installed, err := s.st.ListPlatformInstalls()
	if err != nil {
		return nil, 0, err
	}
	counts := map[string]int{}
	if s.rank != nil {
		if charts, err := s.rank.ListCharts(); err == nil {
			for _, c := range charts {
				counts[c.Chart.Provider]++
			}
		}
	}
	all := platformpkg.FilterList(s.platformCatalog(ctx), q)
	all = dedupePlatforms(all)
	if installedOnly {
		filtered := all[:0]
		for _, p := range all {
			if installed[p.ID] {
				filtered = append(filtered, p)
			}
		}
		all = filtered
	}
	if mode != "" {
		filtered := all[:0]
		for _, p := range all {
			if p.Mode == mode {
				filtered = append(filtered, p)
			}
		}
		all = filtered
	}
	total := len(all)
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 2000 {
		limit = 50
	}
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	out := make([]platformpkg.Info, 0, end-offset)
	for _, p := range all[offset:end] {
		out = append(out, platformpkg.Info{
			Platform: p, Installed: installed[p.ID],
			Configured: installed[p.ID] || counts[p.ID] > 0,
			ChartCount: counts[p.ID],
		})
	}
	return out, total, nil
}

func (s *Server) handlePlatforms(w http.ResponseWriter, r *http.Request) {
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	installedOnly := r.URL.Query().Get("installed") == "1"
	items, total, err := s.platformInfos(r.Context(), r.URL.Query().Get("q"), offset, limit, installedOnly, r.URL.Query().Get("mode"))
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "platforms": items, "total": total})
}

func (s *Server) handlePlatformInstall(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	p, ok := platformpkg.FindIn(s.platformCatalog(r.Context()), r.PathValue("id"))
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
	items, _, err := s.platformInfos(r.Context(), "", 0, 2000, false, "")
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
	platformCharts := make([]any, 0)
	if p.Mode == "chart" {
		for _, c := range charts {
			if c.Chart.Provider == p.ID {
				platformCharts = append(platformCharts, c)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "platform": info, "charts": platformCharts})
}

// dedupePlatforms 按 ID 和显示名去重；yt-dlp extractor 可能存在多个同义项，
// 平台目录里只应该出现一次。
func dedupePlatforms(list []platformpkg.Platform) []platformpkg.Platform {
	seenID := make(map[string]bool, len(list))
	seenName := make(map[string]bool, len(list))
	out := make([]platformpkg.Platform, 0, len(list))
	for _, p := range list {
		id := strings.ToLower(strings.TrimSpace(p.ID))
		name := strings.ToLower(strings.TrimSpace(p.Name))
		if (id != "" && seenID[id]) || (name != "" && seenName[name]) {
			continue
		}
		if id != "" {
			seenID[id] = true
		}
		if name != "" {
			seenName[name] = true
		}
		out = append(out, p)
	}
	return out
}

func (s *Server) handlePlatformUninstall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		id = strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/platforms/"), "/")
	}
	if err := s.st.UninstallPlatform(id); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
