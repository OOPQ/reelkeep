package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

type chartJob struct {
	ChartID      string `json:"chartId"`
	ChartName    string `json:"chartName"`
	Phase        string `json:"phase"`
	Running      bool   `json:"running"`
	Done         int    `json:"done"`
	Total        int    `json:"total"`
	CoversDone   int    `json:"coversDone"`
	CoversTotal  int    `json:"coversTotal"`
	CoversFailed int    `json:"coversFailed"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	Error        string `json:"error"`
}

func (s *Server) chartJobInfo() *chartJob {
	s.chartJobMu.Lock()
	defer s.chartJobMu.Unlock()
	if s.chartJob == nil {
		return nil
	}
	copy := *s.chartJob
	return &copy
}

func (s *Server) setChartJob(j chartJob) {
	s.chartJobMu.Lock()
	s.chartJob = &j
	s.chartJobMu.Unlock()
}

func (s *Server) updateChartJob(fn func(*chartJob)) {
	s.chartJobMu.Lock()
	if s.chartJob != nil {
		fn(s.chartJob)
	}
	s.chartJobMu.Unlock()
}

func (s *Server) handleCharts(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "charts": []any{}})
		return
	}
	charts, err := s.rank.ListCharts()
	if r.URL.Query().Get("includeDeleted") == "1" || r.URL.Query().Get("includeDeleted") == "true" {
		charts, err = s.rank.ListChartsIncludingDeleted()
	}
	if err != nil {
		bad(w, err.Error())
		return
	}
	for i := range charts {
		charts[i].PageURL = s.chartPageURL(charts[i].Chart)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "charts": charts})
}

// chartPageURL 返回给人看的榜单页面；失败时为空，由前端隐藏链接。
func (s *Server) chartPageURL(c model.RankChart) string {
	raw := strings.TrimSpace(c.URLTemplate)
	switch strings.ToLower(c.Engine) {
	case "ytdlp":
		raw = strings.ReplaceAll(raw, "{page}", "1")
		if chartHTTPURL(raw) {
			return raw
		}
	case "bilibili":
		return "https://www.bilibili.com/v/popular/rank/all"
	case "rule":
		if s.reg == nil || strings.TrimSpace(c.SourceID) == "" {
			return ""
		}
		m, ok := s.reg.Manifest(c.SourceID)
		if !ok {
			return ""
		}
		base := strings.TrimRight(strings.TrimSpace(m.SiteURL), "/")
		for _, r := range m.Ranks {
			if r.Key != c.ChartKey {
				continue
			}
			path := strings.TrimSpace(r.Path)
			if path == "" {
				return ""
			}
			if chartHTTPURL(path) {
				return path
			}
			if base == "" {
				return ""
			}
			path = strings.ReplaceAll(path, "{page}", "1")
			return base + "/" + strings.TrimLeft(path, "/")
		}
	}
	return ""
}

func chartHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s *Server) handleChartCatalog(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	items := rankpkg.BilibiliCatalog()
	if s.reg != nil {
		for _, ls := range s.reg.ListSources() {
			if strings.TrimSpace(ls.ListURL) != "" {
				items = append(items, rankpkg.CatalogFromListSource(ls.Key, ls.Name, ls.Provider, ls.ListURL))
			}
			for _, rk := range ls.Ranks {
				if strings.TrimSpace(rk.Key) == "" {
					continue
				}
				items = append(items, rankpkg.CatalogFromSourceRank(ls.Key, ls.Name, ls.Provider, rk))
			}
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
		upstream(w, errChartFailed, err.Error())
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

type chartFetchSummary struct {
	Total    int `json:"total"`
	New      int `json:"new"`
	Existing int `json:"existing"`
	Ignored  int `json:"ignored"`
}

func (s *Server) chartFetchSummary(chartID string, snap model.RankSnapshot) chartFetchSummary {
	out := chartFetchSummary{Total: len(snap.Entries)}
	statuses, _, err := s.chartEntryStatuses(chartID, snap.Entries)
	if err != nil {
		return out
	}
	for _, entry := range snap.Entries {
		switch statuses[entry.Token] {
		case "", "new", "failed":
			out.New++
		case "ignored":
			out.Ignored++
		default:
			out.Existing++
		}
	}
	return out
}

func (s *Server) handleChartFetch(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	if j := s.chartJobInfo(); j != nil && j.Running {
		conflict(w, errTaskRunning, "已有榜单任务进行中")
		return
	}
	chart, _, _ := s.rank.Chart(id)
	var body struct {
		Period      string `json:"period"`
		Pages       int    `json:"pages"`
		Limit       int    `json:"limit"`
		Skip        int    `json:"skip"`
		Incremental bool   `json:"incremental"`
	}
	_ = decodeJSON(r, &body)
	known := map[string]bool{}
	if body.Incremental {
		if latest, ok, latestErr := s.rank.Latest(id); latestErr == nil && ok {
			if statuses, _, statusErr := s.chartEntryStatuses(id, latest.Entries); statusErr == nil {
				for token, status := range statuses {
					if status != "" && status != "new" && status != "failed" {
						known[token] = true
					}
				}
			}
		}
	}
	s.setChartJob(chartJob{
		ChartID: id, ChartName: chart.Name, Phase: "fetching", Running: true,
		StartedAt: time.Now().Format("2006-01-02 15:04:05"),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	snap, unchanged, err := s.rank.Fetch(ctx, id, rankpkg.Request{
		Period: body.Period, Pages: body.Pages, Limit: body.Limit, Skip: body.Skip,
		Incremental: body.Incremental, KnownTokens: known, StopAfter: 5,
	})
	if err != nil {
		s.updateChartJob(func(j *chartJob) {
			j.Running = false
			j.Phase = "failed"
			j.Error = err.Error()
			j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		})
		upstream(w, errChartFailed, err.Error())
		return
	}
	if unchanged {
		summary := s.chartFetchSummary(id, snap)
		s.updateChartJob(func(j *chartJob) {
			j.Running = false
			j.Phase = "done"
			j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unchanged": true, "snapshot": snap, "summary": summary})
		return
	}
	summary := s.chartFetchSummary(id, snap)
	missing := 0
	for _, e := range snap.Entries {
		if strings.TrimSpace(e.CoverURL) == "" && strings.TrimSpace(e.PageURL) != "" && missing < 16 {
			missing++
		}
	}
	s.updateChartJob(func(j *chartJob) {
		j.Phase = "saving"
		j.Total = len(snap.Entries)
		j.CoversTotal = missing
	})
	if missing == 0 {
		s.updateChartJob(func(j *chartJob) {
			j.Running = false
			j.Phase = "done"
			j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		})
	} else {
		s.updateChartJob(func(j *chartJob) { j.Phase = "covers" })
		go s.repairChartCovers(snap)
	}
	// 自动处理只对新快照生效；发生在快照落库之后，失败不影响榜单抓取结果。
	s.runChartAuto(chart)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unchanged": false, "snapshot": snap, "summary": summary})
}

func (s *Server) repairChartCovers(snap model.RankSnapshot) {
	client := s.ytClient()
	var todo []model.RankEntry
	for _, e := range snap.Entries {
		if strings.TrimSpace(e.CoverURL) != "" || strings.TrimSpace(e.PageURL) == "" {
			continue
		}
		if len(todo) >= 16 {
			break
		}
		todo = append(todo, e)
	}
	if len(todo) == 0 {
		s.finishChartJob()
		return
	}
	s.updateChartJob(func(j *chartJob) {
		j.CoversTotal = len(todo)
		j.Phase = "covers"
	})
	var pending []model.RankEntry
	for _, e := range todo {
		provider, native, _ := identity.ParseToken(e.Token)
		if provider == "ytdlp" && strings.Contains(strings.ToLower(e.PageURL), "youtube.com") {
			provider = "youtube"
		}
		if provider == "youtube" && native != "" {
			cover := "https://i.ytimg.com/vi/" + native + "/hqdefault.jpg"
			_ = s.st.UpdateRankEntryCover(snap.ID, e.Token, cover)
			s.updateChartJob(func(j *chartJob) { j.CoversDone++ })
			continue
		}
		pending = append(pending, e)
	}
	if len(pending) == 0 {
		s.finishChartJob()
		return
	}
	if client == nil {
		s.updateChartJob(func(j *chartJob) {
			j.CoversFailed += len(pending)
			j.CoversDone += len(pending)
		})
		s.finishChartJob()
		return
	}
	workers := 4
	if len(pending) < workers {
		workers = len(pending)
	}
	jobs := make(chan model.RankEntry)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for e := range jobs {
				provider, native, _ := identity.ParseToken(e.Token)
				ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
				info, err := client.Extract(ctx, e.PageURL)
				cancel()
				cover := ""
				if err == nil {
					cover = strings.TrimSpace(info.Thumbnail)
					area := 0
					for _, t := range info.Thumbnails {
						if t.URL != "" && t.Width*t.Height >= area {
							cover, area = t.URL, t.Width*t.Height
						}
					}
					if cover == "" && provider == "youtube" && native != "" {
						cover = "https://i.ytimg.com/vi/" + native + "/hqdefault.jpg"
					}
				}
				if cover != "" {
					_ = s.st.UpdateRankEntryCover(snap.ID, e.Token, cover)
				}
				s.updateChartJob(func(j *chartJob) {
					j.CoversDone++
					if cover == "" {
						j.CoversFailed++
					}
				})
			}
		}()
	}
	for _, e := range pending {
		jobs <- e
	}
	close(jobs)
	wg.Wait()
	s.finishChartJob()
}

func (s *Server) finishChartJob() {
	s.updateChartJob(func(j *chartJob) {
		j.Running = false
		j.Phase = "done"
		j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	})
}

func (s *Server) handleChartLatest(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" && status != "all" {
		snap, ok, err := s.rank.Latest(id)
		if err != nil {
			bad(w, err.Error())
			return
		}
		if !ok {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": nil, "total": 0})
			return
		}
		statuses, _, err := s.chartEntryStatuses(id, snap.Entries)
		if err != nil {
			bad(w, err.Error())
			return
		}
		filtered := make([]model.RankEntry, 0, len(snap.Entries))
		for _, entry := range snap.Entries {
			current := statuses[entry.Token]
			if current == "" {
				current = "new"
			}
			if current == status {
				filtered = append(filtered, entry)
			}
		}
		total := len(filtered)
		snapshotTotal := snap.Total
		if limit <= 0 || limit > 500 {
			limit = 20
		}
		if offset < 0 {
			offset = 0
		}
		if offset > total {
			offset = total
		}
		end := offset + limit
		if end > total {
			end = total
		}
		snap.Entries = filtered[offset:end]
		snap.Total = total
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "snapshot": snap, "total": total, "snapshotTotal": snapshotTotal, "offset": offset, "limit": limit,
		})
		return
	}
	snap, ok, err := s.rank.Latest(id)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": nil, "total": 0})
		return
	}
	statuses, _, err := s.chartEntryStatuses(id, snap.Entries)
	if err != nil {
		bad(w, err.Error())
		return
	}
	visible := make([]model.RankEntry, 0, len(snap.Entries))
	for _, entry := range snap.Entries {
		// “全部”默认隐藏已忽略条目；要看忽略项用 status=ignored。
		if statuses[entry.Token] != "ignored" {
			visible = append(visible, entry)
		}
	}
	snapshotTotal := len(snap.Entries)
	total := len(visible)
	if limit <= 0 || limit > 500 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	snap.Entries = visible[offset:end]
	snap.Total = total
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "snapshot": snap, "total": total, "snapshotTotal": snapshotTotal, "offset": offset, "limit": limit,
	})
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
	chart, _, _ := s.rank.Chart(id)
	row, ok := rankpkg.EntryRow(entry, chart.Engine)
	if !ok {
		bad(w, "榜单条目无法转换")
		return
	}
	staged, skipped, err := s.stageRows([]model.Row{row}, "chart", "chart:"+id, chart.Name, id, chart.ChartKey)
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "staged": staged, "skipped": skipped})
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
	chart, _, _ := s.rank.Chart(id)
	snap, ok, err := s.rank.Latest(id)
	if err != nil || !ok {
		bad(w, "榜单还没有快照")
		return
	}
	if snap.Status != "ok" {
		bad(w, "最近一次榜单抓取失败，先重新抓取")
		return
	}
	statuses, _, err := s.chartEntryStatuses(id, snap.Entries)
	if err != nil {
		bad(w, err.Error())
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	rows := make([]model.Row, 0, body.Limit)
	skippedBefore := 0
	for _, e := range snap.Entries {
		if !chartEntryActionable(statuses[e.Token]) {
			skippedBefore++
			continue
		}
		if len(rows) >= body.Limit {
			break
		}
		row, ok := rankpkg.EntryRow(e, chart.Engine)
		if !ok {
			continue
		}
		row.FirstSeen = now
		row.LastSeen = now
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		bad(w, "榜单没有新的可导入条目")
		return
	}
	staged, skipped, err := s.stageRows(rows, "chart", "chart:"+id, chart.Name, id, chart.ChartKey)
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "staged": staged, "skipped": skipped + skippedBefore, "snapshot": snap.ID,
		"added": 0, "updated": 0,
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
