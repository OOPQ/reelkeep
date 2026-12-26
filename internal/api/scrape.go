package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// handleScrape 启动一次抓取任务。
func (s *Server) handleScrape(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source          string   `json:"source"`
		ListSource      string   `json:"listSource"`
		Rank            string   `json:"rank"`
		URL             string   `json:"url"`
		URLs            []string `json:"urls"`
		AllowWeb        bool     `json:"allowWeb"`
		Pages           []int    `json:"pages"`
		Limit           int      `json:"limit"`
		Skip            int      `json:"skip"`
		DetailWorkers   int      `json:"detailWorkers"`
		IncrementalDays int      `json:"incrementalDays"`
		SkipDeleted     *bool    `json:"skipDeleted"`
		Incremental     *bool    `json:"incremental"`
		Download        bool     `json:"download"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if body.DetailWorkers < 0 || body.DetailWorkers > 16 {
		badCode(w, errInvalidWorkers, "详情并发必须在 0–16 之间")
		return
	}
	if body.IncrementalDays < 0 || body.IncrementalDays > 30 {
		badCode(w, errInvalidDays, "增量天数必须在 0–30 之间")
		return
	}
	urls := normalizeLinkURLs(body.URL, body.URLs)
	if len(urls) > 0 {
		if len(urls) > 50 {
			bad(w, "一次最多抓取 50 个链接")
			return
		}
		targets, jobSource, err := s.resolveLinkTargets(urls, body.Source, body.AllowWeb)
		if err != nil {
			bad(w, err.Error())
			return
		}
		skipDeleted := true
		if body.SkipDeleted != nil {
			skipDeleted = *body.SkipDeleted
		}
		_ = s.st.SetLinkCandidateStatusByURLs(urls, "queued")
		ctx, cancel := context.WithCancel(context.Background())
		j := &scrapeJob{
			Source: jobSource, Rank: "url", TargetURL: urls[0], TargetURLs: urls,
			Total: len(urls), Running: true, Started: time.Now(), Phase: "details", Cancel: cancel,
		}
		s.jobMu.Lock()
		if s.job != nil && s.job.isRunning() {
			s.jobMu.Unlock()
			cancel()
			conflict(w, errTaskRunning, "已有抓取任务在跑，等它结束")
			return
		}
		s.job = j
		s.jobMu.Unlock()
		go s.runScrapeURLs(ctx, j, targets, skipDeleted, body.Download)
		s.logbuf.Add("scrape", fmt.Sprintf("开始链接抓取 %d 条", len(urls)))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": j.info()})
		return
	}
	if body.ListSource != "" {
		ls, ok := s.reg.GetList(body.ListSource)
		if !ok {
			bad(w, "未知列表源："+body.ListSource)
			return
		}
		detailSrc, ok := s.reg.Get("ytdlp")
		if !ok {
			bad(w, "yt-dlp Provider 未启用，无法补全列表详情")
			return
		}
		detail, ok := detailSrc.(source.URLScraper)
		if !ok {
			bad(w, "yt-dlp Provider 不支持详情解析")
			return
		}
		skipDeleted := true
		if body.SkipDeleted != nil {
			skipDeleted = *body.SkipDeleted
		}
		incremental := true
		if body.Incremental != nil {
			incremental = *body.Incremental
		}
		pages := body.Pages
		if len(pages) == 0 && body.Limit <= 0 {
			pages = []int{1}
		}
		if len(pages) > 20 {
			bad(w, "一次最多 20 页")
			return
		}
		if body.Limit < 0 || body.Limit > 500 || body.Skip < 0 || (body.Limit == 0 && body.Skip > 0) {
			bad(w, "抓取范围无效：单次最多 500 条；起点/终点不限，按自动翻页抓取")
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		j := &scrapeJob{
			Source: body.ListSource, Rank: body.Rank, Pages: pages, Limit: body.Limit, Skip: body.Skip,
			DetailWorkers: body.DetailWorkers, IncrementalDays: body.IncrementalDays,
			Total: body.Limit, Running: true, Started: time.Now(), Phase: "list", Cancel: cancel,
		}
		s.jobMu.Lock()
		if s.job != nil && s.job.isRunning() {
			s.jobMu.Unlock()
			cancel()
			conflict(w, errTaskRunning, "已有抓取任务在跑，等它结束")
			return
		}
		s.job = j
		s.jobMu.Unlock()

		src := &source.ListSourceAdapter{List: ls, Detail: detail}
		go s.runScrape(ctx, j, src, skipDeleted, incremental)
		s.logbuf.Add("scrape", fmt.Sprintf("开始列表抓取 %s / %s", body.ListSource, body.Rank))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": j.info()})
		return
	}
	if body.Source == "" {
		bad(w, "请选择源")
		return
	}
	m, ok := s.reg.Manifest(body.Source)
	if !ok {
		bad(w, "未知源："+body.Source)
		return
	}
	if m.Deprecated {
		bad(w, "源已退役："+body.Source+"；请改用 Provider 或列表源")
		return
	}
	if !hasCap(m.Capabilities, "scrape") {
		bad(w, "源 "+body.Source+" 不支持抓取")
		return
	}
	if body.Rank != "" && len(m.Ranks) > 0 && !hasRank(m.Ranks, body.Rank) {
		bad(w, "源 "+body.Source+" 没有榜单："+body.Rank)
		return
	}
	src, ok := s.reg.Get(body.Source)
	if !ok {
		bad(w, "源 "+body.Source+" 没有实现")
		return
	}
	pages := body.Pages
	// 只给 limit 时由 rule.Scrape 自动翻页，直到够数或没有新条目
	if len(pages) == 0 && body.Limit <= 0 {
		pages = []int{1}
	}
	if len(pages) > 20 {
		bad(w, "一次最多 20 页")
		return
	}
	if body.Limit < 0 || body.Limit > 500 || body.Skip < 0 || (body.Limit == 0 && body.Skip > 0) {
		bad(w, "抓取范围无效：单次最多 500 条；起点/终点不限，按自动翻页抓取")
		return
	}
	skipDeleted := true
	if body.SkipDeleted != nil {
		skipDeleted = *body.SkipDeleted
	}
	incremental := true
	if body.Incremental != nil {
		incremental = *body.Incremental
	}

	ctx, cancel := context.WithCancel(context.Background())
	j := &scrapeJob{
		Source: body.Source, Rank: body.Rank, Pages: pages, Limit: body.Limit, Skip: body.Skip, Total: body.Limit,
		DetailWorkers: body.DetailWorkers, IncrementalDays: body.IncrementalDays,
		Running: true, Started: time.Now(), Phase: "list", Cancel: cancel,
	}
	s.jobMu.Lock()
	if s.job != nil && s.job.isRunning() {
		s.jobMu.Unlock()
		cancel()
		conflict(w, errTaskRunning, "已有抓取任务在跑，等它结束")
		return
	}
	s.job = j
	s.jobMu.Unlock()

	go s.runScrape(ctx, j, src, skipDeleted, incremental)
	pageLabel := fmt.Sprintf("%d 页", len(pages))
	if len(pages) == 0 {
		pageLabel = "自动翻页"
	}
	s.logbuf.Add("scrape", fmt.Sprintf("开始抓取 %s / %s（%s）", body.Source, body.Rank, pageLabel))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": j.info()})
}

func (s *Server) runScrape(ctx context.Context, j *scrapeJob, src source.Source, skipDeleted, incremental bool) {
	runID := time.Now().Format("20060102-150405") + "-" + sanitizeName(j.Source) + "-" + sanitizeName(j.Rank)
	j.logf("run=%s source=%s rank=%s pages=%v limit=%d skip=%d", runID, j.Source, j.Rank, j.Pages, j.Limit, j.Skip)

	// 增量：最近 N 天抓过的条目不再请求详情页，只更新列表字段。
	// 窗口优先用请求参数，其次是解析器声明，最后回退 3 天。
	var known map[string]bool
	if incremental {
		days := j.IncrementalDays
		if days <= 0 {
			days = 3
			if m, ok := s.reg.Manifest(j.Source); ok && m.IncrementalDays > 0 {
				days = m.IncrementalDays
			}
		}
		cutoff := time.Now().AddDate(0, 0, -days).Format("2006-01-02 15:04:05")
		s.mu.RLock()
		known = make(map[string]bool, len(s.rows))
		for i := range s.rows {
			if s.rows[i].LastSeen >= cutoff {
				known[s.rows[i].Token] = true
				known[strings.ToLower(s.rows[i].Token)] = true
			}
		}
		s.mu.RUnlock()
		j.logf("增量：%d 条最近 %d 天抓过，跳过详情", len(known), days)
	}

	var rows []model.Row
	report := &source.ScrapeReport{}
	j.mu.Lock()
	j.Report = report
	j.mu.Unlock()
	err := src.Scrape(ctx, source.ScrapeRequest{
		Rank:          j.Rank,
		Pages:         j.Pages,
		Limit:         j.Limit,
		Skip:          j.Skip,
		PageSize:      50,
		Incremental:   incremental,
		KnownTokens:   known,
		DetailWorkers: j.DetailWorkers,
		Report:        report,
		Progress: func(phase string, done, total int) {
			j.setPhase(phase)
			j.progress(done, total)
		},
	}, func(r model.Row) error {
		rows = append(rows, r)
		j.mu.Lock()
		j.Done = len(rows)
		j.mu.Unlock()
		return nil
	})
	if empty := report.EmptyFields(); len(empty) > 0 {
		j.logf("字段诊断：空字段 %v", empty)
	}
	if err != nil {
		j.logf("抓取失败: %v", err)
		s.writeScrapeDiag(runID, j, rows, "failed", err.Error(), 0, 0, 0)
		j.finish(err)
		if s.srcMgr != nil {
			s.srcMgr.RecordResult(j.Source, err)
		}
		s.logbuf.Add("scrape", "抓取失败："+err.Error())
		return
	}

	staged, skipped, mergeErr := s.stageRows(rows, "list", runID, "", "", "")
	if mergeErr != nil {
		j.logf("写入待入库失败: %v", mergeErr)
		s.writeScrapeDiag(runID, j, rows, "failed", mergeErr.Error(), 0, 0, skipped)
		j.finish(mergeErr)
		if s.srcMgr != nil {
			s.srcMgr.RecordResult(j.Source, mergeErr)
		}
		return
	}

	j.mu.Lock()
	j.Added, j.Updated, j.Staged, j.Skipped = 0, 0, staged, skipped
	j.Total = len(rows)
	j.mu.Unlock()
	j.logf("完成: 抓取 %d，待入库 %d，跳过 %d", len(rows), staged, skipped)
	s.writeScrapeDiag(runID, j, rows, "ok", "", 0, 0, skipped)
	j.finish(nil)
	if s.srcMgr != nil {
		s.srcMgr.RecordResult(j.Source, nil)
	}
	s.logbuf.Add("scrape", fmt.Sprintf("%s 抓取完成：待入库 %d", j.Source, staged))
}

// applyScrape 把抓取结果合并进台账：新条目入库，旧条目只覆盖抓取字段，用户字段保持。
func (s *Server) applyScrape(in []model.Row, skipDeleted bool) (added, updated, skipped int, addedTokens []string, err error) {
	now := time.Now().Format("2006-01-02 15:04:05")
	s.mu.Lock()
	idx := make(map[string]int, len(s.rows))
	idxLower := make(map[string]int, len(s.rows))
	for i := range s.rows {
		idx[s.rows[i].Token] = i
		idxLower[strings.ToLower(s.rows[i].Token)] = i
	}
	dirty := make([]model.Row, 0, len(in))
	for _, r := range in {
		if r.Token == "" || r.URL == "" {
			skipped++
			continue
		}
		key := strings.ToLower(r.Token)
		if skipDeleted {
			if _, ok := s.deleted[key]; ok {
				skipped++
				continue
			}
			// token 迁移后旧删除记录可能只对得上 uid。
			if uid := model.MediaUID(r.Source, r.SourceID, r.Token); uid != "" {
				if _, ok := s.deleted[strings.ToLower(uid)]; ok {
					skipped++
					continue
				}
			}
		}
		i, ok := idx[r.Token]
		if !ok {
			i, ok = idxLower[key]
		}
		if ok {
			cur := &s.rows[i]
			if cur.Status == "recycled" {
				skipped++
				continue
			}
			mergeScraped(cur, r, now)
			dirty = append(dirty, *cur)
			updated++
			continue
		}
		r.Status = "new"
		if r.UID == "" {
			r.UID = model.MediaUID(r.Source, r.SourceID, r.Token)
		}
		if r.FirstSeen == "" {
			r.FirstSeen = now
		}
		r.LastSeen = now
		s.rows = append(s.rows, r)
		if r.UID != "" {
			s.uids.Store(r.Token, r.UID)
		}
		idx[r.Token] = len(s.rows) - 1
		idxLower[key] = len(s.rows) - 1
		dirty = append(dirty, r)
		added++
		addedTokens = append(addedTokens, r.Token)
	}
	if added+updated > 0 {
		s.rev++
		s.rowsRev++
	}
	s.mu.Unlock()

	if len(dirty) > 0 {
		if err := s.st.UpsertRows(dirty); err != nil {
			return 0, 0, 0, nil, err
		}
	}
	return added, updated, skipped, addedTokens, nil
}

func mergeScraped(dst *model.Row, src model.Row, now string) {
	setIf := func(d *string, v string) {
		if strings.TrimSpace(v) != "" {
			*d = v
		}
	}
	setIf(&dst.Title, src.Title)
	setIf(&dst.URL, src.URL)
	setIf(&dst.CoverURL, src.CoverURL)
	setIf(&dst.PageURL, src.PageURL)
	setIf(&dst.Duration, src.Duration)
	setIf(&dst.Seconds, src.Seconds)
	setIf(&dst.Res, src.Res)
	setIf(&dst.Views, src.Views)
	setIf(&dst.Likes, src.Likes)
	setIf(&dst.Uploaded, src.Uploaded)
	setIf(&dst.Extra, src.Extra)
	setIf(&dst.Rank, src.Rank)
	setIf(&dst.Page, src.Page)
	setIf(&dst.DownloadKind, src.DownloadKind)
	setIf(&dst.DownloadHeaders, src.DownloadHeaders)
	dst.LastSeen = now
	// Status / Fav / Rating / Note / PlayCount / LastPlay / File* / Recycled* 一律不动
}
