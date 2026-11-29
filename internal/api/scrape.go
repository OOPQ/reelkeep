package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// pickLinkSource 把链接归类到源：先按 host 匹配，同 host 多源时用源包声明的
// linkMatch 正则按路径区分；都没命中就取第一个候选，最后回退到网页解析器。
func (s *Server) pickLinkSource(raw string) (string, source.Source, bool) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(lower, "magnet:") {
		src, ok := s.reg.Get("web")
		return "web", src, ok
	}
	u, err := url.Parse(raw)
	if err == nil && u.Hostname() != "" {
		host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		type candidate struct {
			key     string
			src     source.Source
			matched bool
			pathLen int
		}
		var candidates []candidate
		for _, m := range s.reg.Enabled() {
			if m.Key == "web" || m.SiteURL == "" {
				continue
			}
			hostOK := false
			su, uerr := url.Parse(m.SiteURL)
			if uerr == nil && strings.TrimPrefix(strings.ToLower(su.Hostname()), "www.") == host {
				hostOK = true
			} else {
				for _, h := range m.LinkHosts {
					if strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "www.") == host {
						hostOK = true
						break
					}
				}
			}
			if !hostOK {
				continue
			}
			src, ok := s.reg.Get(m.Key)
			if !ok {
				continue
			}
			if _, ok := src.(source.URLScraper); !ok {
				continue
			}
			matched := false
			for _, pat := range m.LinkMatch {
				if re, err := regexp.Compile(pat); err == nil && re.MatchString(u.Path) {
					matched = true
					break
				}
			}
			if !matched {
				// 没写 linkMatch 的旧源包：按榜单路径的静态前缀猜一次。
				for _, r := range m.Ranks {
					if pre := rankPathPrefix(r.Path); pre != "" && pathHasPrefix(u.Path, pre) {
						matched = true
						break
					}
				}
			}
			candidates = append(candidates, candidate{m.Key, src, matched, len(su.Path)})
		}
		best := -1
		for i, c := range candidates {
			switch {
			case best < 0:
				best = i
			case c.matched && !candidates[best].matched:
				best = i
			case c.matched == candidates[best].matched && c.pathLen > candidates[best].pathLen:
				best = i
			}
		}
		if best >= 0 {
			return candidates[best].key, candidates[best].src, true
		}
	}
	src, ok := s.reg.Get("other")
	return "other", src, ok
}

// rankPathPrefix 取榜单路径里查询串/占位符之前的静态路径（"/video?page={page}" → "/video"）。
func rankPathPrefix(p string) string {
	if i := strings.IndexAny(p, "{?&#"); i >= 0 {
		p = p[:i]
	}
	p = strings.TrimRight(strings.TrimSpace(p), "/")
	if len(p) <= 1 {
		return ""
	}
	return p
}

// pathHasPrefix 判断 URL 路径是否落在静态前缀下，要求边界是 / ? 或结尾，
// 这样 "/video" 不会把 "/videos/1" 也算进去。
func pathHasPrefix(path, prefix string) bool {
	path = strings.ToLower(path)
	prefix = strings.ToLower(prefix)
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	rest := path[len(prefix):]
	return rest == "" || rest[0] == '/' || rest[0] == '?' || rest[0] == '&'
}

// scrapeJob 是一次抓取任务（同一时间只允许一个）。
type scrapeJob struct {
	mu          sync.Mutex
	Source      string
	Rank        string
	Pages       []int
	Limit       int
	Skip        int
	TargetURL   string
	TargetURLs  []string
	Running     bool
	Started     time.Time
	Finished    time.Time
	Phase       string
	Done        int
	Total       int
	Added       int
	Updated     int
	Skipped     int
	Failed      int
	AddedTokens []string
	Err         string
	Logs        []string
	Cancel      context.CancelFunc
}

type linkTarget struct {
	URL     string
	Source  string
	Scraper source.URLScraper
}

func (j *scrapeJob) logf(format string, args ...any) {
	line := fmt.Sprintf("%s %s", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
	j.mu.Lock()
	j.Logs = append(j.Logs, line)
	if len(j.Logs) > 200 {
		j.Logs = j.Logs[len(j.Logs)-200:]
	}
	j.mu.Unlock()
}

func (j *scrapeJob) setPhase(phase string) {
	j.mu.Lock()
	j.Phase = phase
	j.mu.Unlock()
}

func (j *scrapeJob) progress(done, total int) {
	j.mu.Lock()
	j.Done = done
	if total > 0 {
		j.Total = total
	}
	j.mu.Unlock()
}

func (j *scrapeJob) finish(err error) {
	j.mu.Lock()
	j.Running = false
	j.Finished = time.Now()
	j.Phase = "done"
	if err != nil {
		j.Err = err.Error()
	}
	j.mu.Unlock()
}

func (j *scrapeJob) isRunning() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Running
}

func (j *scrapeJob) info() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	elapsed := 0.0
	if j.Running {
		elapsed = time.Since(j.Started).Seconds()
	} else if !j.Finished.IsZero() {
		elapsed = j.Finished.Sub(j.Started).Seconds()
	}
	speed, eta := 0.0, 0.0
	if elapsed > 0 && j.Done > 0 {
		speed = float64(j.Done) / elapsed
		if j.Total > j.Done {
			eta = float64(j.Total-j.Done) / speed
		}
	}
	progress := map[string]any{
		"phase": j.Phase, "done": j.Done, "total": j.Total,
		"elapsed": round1(elapsed), "speed": round1(speed), "eta": round1(eta),
		"at":    time.Now().Format("15:04:05"),
		"added": j.Added, "updated": j.Updated, "count": j.Added + j.Updated, "failed": j.Failed,
		"addedTokens": append([]string{}, j.AddedTokens...),
		"kind":        "scrape", "error": j.Err,
	}
	if !j.Finished.IsZero() {
		progress["finishedAt"] = j.Finished.UnixMilli()
	}
	return map[string]any{
		"running":  j.Running,
		"elapsed":  round1(elapsed),
		"rank":     j.Rank,
		"progress": progress,
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// jobInfo 返回给 /api/state 的 job 字段；结束 60 秒后自动清理。
func (s *Server) jobInfo() any {
	s.jobMu.Lock()
	j := s.job
	if j == nil {
		s.jobMu.Unlock()
		return nil
	}
	if !j.isRunning() {
		j.mu.Lock()
		finished := j.Finished
		j.mu.Unlock()
		if !finished.IsZero() && time.Since(finished) > 60*time.Second {
			s.job = nil
			s.jobMu.Unlock()
			return nil
		}
	}
	s.jobMu.Unlock()
	return j.info()
}

// handleScrape 启动一次抓取任务。
func (s *Server) handleScrape(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source      string            `json:"source"`
		ListSource  string            `json:"listSource"`
		Rank        string            `json:"rank"`
		URL         string            `json:"url"`
		URLs        []string          `json:"urls"`
		Picks       map[string]string `json:"picks"`
		Pages       []int             `json:"pages"`
		Limit       int               `json:"limit"`
		Skip        int               `json:"skip"`
		SkipDeleted *bool             `json:"skipDeleted"`
		Incremental *bool             `json:"incremental"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"})
		return
	}
	urls := normalizeLinkURLs(body.URL, body.URLs)
	if len(urls) > 0 {
		if len(urls) > 50 {
			bad(w, "一次最多抓取 50 个链接")
			return
		}
		targets, jobSource, err := s.resolveLinkTargets(urls, body.Source)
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
			bad(w, "已有抓取任务在跑，等它结束")
			return
		}
		s.job = j
		s.jobMu.Unlock()
		go s.runScrapeURLs(ctx, j, targets, skipDeleted, body.Picks)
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
			Total: body.Limit, Running: true, Started: time.Now(), Phase: "list", Cancel: cancel,
		}
		s.jobMu.Lock()
		if s.job != nil && s.job.isRunning() {
			s.jobMu.Unlock()
			cancel()
			bad(w, "已有抓取任务在跑，等它结束")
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
		Running: true, Started: time.Now(), Phase: "list", Cancel: cancel,
	}
	s.jobMu.Lock()
	if s.job != nil && s.job.isRunning() {
		s.jobMu.Unlock()
		cancel()
		bad(w, "已有抓取任务在跑，等它结束")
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

	// 增量：最近 3 天抓过的条目不再请求详情页，只更新列表字段。
	var known map[string]bool
	if incremental {
		cutoff := time.Now().AddDate(0, 0, -3).Format("2006-01-02 15:04:05")
		s.mu.RLock()
		known = make(map[string]bool, len(s.rows))
		for i := range s.rows {
			if s.rows[i].LastSeen >= cutoff {
				known[s.rows[i].Token] = true
				known[strings.ToLower(s.rows[i].Token)] = true
			}
		}
		s.mu.RUnlock()
		j.logf("增量：%d 条最近抓过，跳过详情", len(known))
	}

	var rows []model.Row
	err := src.Scrape(ctx, source.ScrapeRequest{
		Rank:        j.Rank,
		Pages:       j.Pages,
		Limit:       j.Limit,
		Skip:        j.Skip,
		PageSize:    50,
		Incremental: incremental,
		KnownTokens: known,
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

	added, updated, skipped, addedTokens, mergeErr := s.applyScrape(rows, skipDeleted)
	if mergeErr != nil {
		j.logf("入库失败: %v", mergeErr)
		s.writeScrapeDiag(runID, j, rows, "failed", mergeErr.Error(), added, updated, skipped)
		j.finish(mergeErr)
		if s.srcMgr != nil {
			s.srcMgr.RecordResult(j.Source, mergeErr)
		}
		return
	}

	j.mu.Lock()
	j.Added, j.Updated, j.Skipped = added, updated, skipped
	j.AddedTokens = addedTokens
	j.Total = len(rows)
	j.mu.Unlock()
	j.logf("完成: 抓取 %d，新增 %d，更新 %d，跳过 %d", len(rows), added, updated, skipped)
	s.writeScrapeDiag(runID, j, rows, "ok", "", added, updated, skipped)
	j.finish(nil)
	if s.srcMgr != nil {
		s.srcMgr.RecordResult(j.Source, nil)
	}
	s.logbuf.Add("scrape", fmt.Sprintf("%s 抓取完成：新增 %d，更新 %d", j.Source, added, updated))
}

// scrapeTarget 自动选择解析方式：源包/旧源优先，失败且没有产出时自动回退 yt-dlp。
// 用户不需要在界面上选择解析引擎。
func (s *Server) scrapeTarget(ctx context.Context, target linkTarget) (rows []model.Row, playlistName string, usedFallback bool, err error) {
	if usePlaylistScraper(target.Scraper) {
		rows, playlistName, err = target.Scraper.(source.PlaylistScraper).ScrapePlaylist(ctx, target.URL)
	} else {
		var row model.Row
		row, err = target.Scraper.ScrapeURL(ctx, target.URL)
		if err == nil {
			rows = []model.Row{row}
		}
	}
	if err == nil || len(rows) > 0 {
		return rows, playlistName, false, err
	}
	if target.Source == "other" || target.Source == "ytdlp" {
		return rows, playlistName, false, err
	}
	ys, ok := s.reg.Get("ytdlp")
	if !ok {
		return rows, playlistName, false, err
	}
	us, ok := ys.(source.URLScraper)
	if !ok {
		return rows, playlistName, false, err
	}
	row, yerr := us.ScrapeURL(ctx, target.URL)
	if yerr != nil {
		return rows, playlistName, false, err
	}
	s.logbuf.Add("scrape", "源解析失败，已自动用 yt-dlp 重试: "+target.URL)
	return []model.Row{row}, "", true, nil
}

// usePlaylistScraper 判断链接抓取是否该走「播放清单」解析：
// 规则源只有在源包里写了 playlist 段才算支持（否则按单条链接处理）。
func usePlaylistScraper(us source.URLScraper) bool {
	ps, ok := us.(source.PlaylistScraper)
	if !ok {
		return false
	}
	if sup, ok := ps.(source.PlaylistSupporter); ok {
		return sup.SupportsPlaylist()
	}
	return true
}

func normalizeLinkURLs(single string, list []string) []string {
	raw := append([]string{}, list...)
	if strings.TrimSpace(single) != "" {
		raw = append([]string{single}, raw...)
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// resolveLinkTargets 为每个链接单独选源，支持一次粘贴多个不同站点的链接。
func (s *Server) resolveLinkTargets(urls []string, explicit string) ([]linkTarget, string, error) {
	targets := make([]linkTarget, 0, len(urls))
	common := ""
	for _, raw := range urls {
		if strings.HasPrefix(strings.ToLower(raw), "magnet:") {
			return nil, "", fmt.Errorf("暂不支持磁力链接")
		}
		srcKey := explicit
		var src source.Source
		var ok bool
		if srcKey == "" {
			srcKey, src, ok = s.pickLinkSource(raw)
		} else {
			if m, found := s.reg.Manifest(srcKey); found && m.Deprecated {
				return nil, "", fmt.Errorf("链接 %s：源 %s 已退役", raw, srcKey)
			}
			src, ok = s.reg.Get(srcKey)
		}
		if !ok {
			return nil, "", fmt.Errorf("链接 %s：未知源 %s", raw, srcKey)
		}
		us, ok := src.(source.URLScraper)
		if !ok {
			return nil, "", fmt.Errorf("链接 %s：源 %s 不支持链接抓取", raw, srcKey)
		}
		if !hasCap(src.Capabilities(), "scrape") {
			return nil, "", fmt.Errorf("链接 %s：源 %s 不支持抓取", raw, srcKey)
		}
		targets = append(targets, linkTarget{URL: raw, Source: srcKey, Scraper: us})
		switch {
		case common == "":
			common = srcKey
		case common != srcKey:
			common = "url"
		}
	}
	return targets, common, nil
}

// linkPreviewItem 是链接抓取前的候选；预览阶段不写台账。
type linkPreviewItem struct {
	ID             int64      `json:"id"`
	BatchID        string     `json:"batchId"`
	URL            string     `json:"url"`
	OK             bool       `json:"ok"`
	Error          string     `json:"error,omitempty"`
	Hint           *linkHint  `json:"hint,omitempty"`
	Source         string     `json:"source"`
	Row            *model.Row `json:"row,omitempty"`
	Playlist       bool       `json:"playlist,omitempty"`
	PlaylistCount  int        `json:"playlistCount,omitempty"`
	Duplicate      bool       `json:"duplicate"`
	DuplicateToken string     `json:"duplicateToken,omitempty"`
	Probed         bool       `json:"probed"`
	Online         bool       `json:"online"`
	Size           int64      `json:"size,omitempty"`
	ContentType    string     `json:"contentType,omitempty"`
	Mode           string     `json:"mode,omitempty"`
	Range          bool       `json:"range,omitempty"`
	ProbeError     string     `json:"probeError,omitempty"`
	Status         string     `json:"status,omitempty"`
}

// linkHint 把失败原因变成用户能点的动作（更新 yt-dlp / 换浏览器重试）。
type linkHint struct {
	Kind    string   `json:"kind"`
	Text    string   `json:"text"`
	Actions []string `json:"actions,omitempty"`
}

// classifyLinkError 按报错内容给出可操作提示；认不出来的不硬猜。
func classifyLinkError(msg string) *linkHint {
	lower := strings.ToLower(msg)
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(lower, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("phantomjs", "openload", "oload"):
		return &linkHint{
			Kind:    "ytdlp_legacy",
			Text:    "这个链接走的是 yt-dlp 旧版 OpenLoad 分支，依赖已停更的 PhantomJS，装它也没用。先更新 yt-dlp；还不行就用浏览器重试。",
			Actions: []string{"update_ytdlp", "retry_browser"},
		}
	case has("登录", "logged-in", "login required", "sign in"):
		return &linkHint{
			Kind:    "login",
			Text:    "站点要求登录态。浏览器兜底用的是独立的无头浏览器，没有你本机的登录 Cookie；需要登录的站点请在设置里给 yt-dlp 配置 Cookie。",
			Actions: []string{"retry_browser"},
		}
	case has("播放器地址"):
		return &linkHint{
			Kind:    "player_page",
			Text:    "页面里只有播放器，没有直链。用浏览器重试会渲染页面并跟进 iframe 抓真正的流地址。",
			Actions: []string{"retry_browser"},
		}
	case has("没有找到 m3u8/mp4"):
		return &linkHint{
			Kind:    "not_found",
			Text:    "静态页面和浏览器都没抓到直链。可以换浏览器重试一次，或直接把播放地址粘进来。",
			Actions: []string{"retry_browser"},
		}
	case has("412", "风控", "http 403", "http 429"):
		return &linkHint{
			Kind:    "blocked",
			Text:    "站点风控拦截。稍后重试，或在设置里配置代理/Cookie。",
			Actions: []string{"retry_browser"},
		}
	}
	return nil
}

func (s *Server) probeLinkMedia(ctx context.Context, target linkTarget, row model.Row) (probed, online bool, size int64, contentType, mode string, ranges bool, errText string) {
	spec := source.DownloadSpec{URL: row.URL, Mode: "http"}
	if src, ok := s.reg.Get(target.Source); ok {
		if dr, ok := src.(source.DownloadResolver); ok {
			if got, err := dr.Resolve(ctx, row); err == nil {
				spec = got
			} else {
				errText = "解析地址失败: " + err.Error()
			}
		}
	}
	probed = true
	if spec.Mode == "" {
		spec.Mode = "http"
	}
	mode = spec.Mode
	if mode == "ytdlp" {
		// 分离音视频交给 yt-dlp 合并下载，这里不做 HTTP 探测。
		return false, false, 0, "", "ytdlp", false, ""
	}
	if strings.TrimSpace(spec.URL) == "" {
		if errText == "" {
			errText = "没有可探测的媒体地址"
		}
		return
	}
	probeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 12 * time.Second}
	do := func(method string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(probeCtx, method, spec.URL, nil)
		if err != nil {
			return nil, err
		}
		for k, v := range spec.Headers {
			req.Header.Set(k, v)
		}
		if spec.UseAuth && s.srcMgr != nil {
			if c := s.srcMgr.Cookie(target.Source); c != "" && req.Header.Get("Cookie") == "" {
				req.Header.Set("Cookie", c)
			}
		}
		req.Header.Set("Range", "bytes=0-0")
		return client.Do(req)
	}
	resp, err := do(http.MethodHead)
	if err != nil || resp.StatusCode >= 400 {
		if resp != nil {
			_ = resp.Body.Close()
		}
		resp, err = do(http.MethodGet)
	}
	if err != nil {
		errText = err.Error()
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		online = true
	}
	contentType = resp.Header.Get("Content-Type")
	ranges = strings.Contains(strings.ToLower(resp.Header.Get("Accept-Ranges")), "bytes") || resp.Header.Get("Content-Range") != ""
	if resp.ContentLength > 0 {
		size = resp.ContentLength
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if i := strings.LastIndex(cr, "/"); i >= 0 {
			if n, e := strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64); e == nil {
				size = n
			}
		}
	}
	if !online && errText == "" {
		errText = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return
}

func (s *Server) handleLinkPreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL    string   `json:"url"`
		URLs   []string `json:"urls"`
		Source string   `json:"source"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	urls := normalizeLinkURLs(body.URL, body.URLs)
	if len(urls) == 0 {
		bad(w, "链接为空")
		return
	}
	if len(urls) > 50 {
		bad(w, "一次最多预览 50 个链接")
		return
	}
	targets, _, err := s.resolveLinkTargets(urls, body.Source)
	if err != nil {
		bad(w, err.Error())
		return
	}

	// 去重索引只在预览开始时快照一次；预览不持有写锁。
	s.mu.RLock()
	byToken := make(map[string]string, len(s.rows))
	byTokenLower := make(map[string]string, len(s.rows))
	byUID := make(map[string]string, len(s.rows))
	byURL := make(map[string]string, len(s.rows)*2)
	for i := range s.rows {
		row := &s.rows[i]
		if row.Status == "recycled" {
			continue
		}
		if row.Token != "" {
			byToken[row.Token] = row.Token
			byTokenLower[strings.ToLower(row.Token)] = row.Token
		}
		if uid := model.MediaUID(row.Source, row.SourceID, row.Token); uid != "" {
			byUID[strings.ToLower(uid)] = row.Token
		}
		for _, u := range []string{row.URL, row.PageURL} {
			if u = strings.TrimSpace(strings.ToLower(u)); u != "" {
				byURL[u] = row.Token
			}
		}
	}
	s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	items := make([]linkPreviewItem, len(targets))
	var itemsMu sync.Mutex
	itemsClosed := false
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(i int, target linkTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				itemsMu.Lock()
				if !itemsClosed {
					items[i] = linkPreviewItem{URL: target.URL, Source: target.Source, Error: "预览超时"}
				}
				itemsMu.Unlock()
				return
			}
			item := linkPreviewItem{URL: target.URL, Source: target.Source}
			rows, _, _, err := s.scrapeTarget(ctx, target)
			if usePlaylistScraper(target.Scraper) {
				item.Playlist = true
				item.PlaylistCount = len(rows)
			}
			var row model.Row
			if len(rows) > 0 {
				row = rows[0]
			}
			if err != nil {
				item.Error = err.Error()
				item.Hint = classifyLinkError(item.Error)
				itemsMu.Lock()
				if !itemsClosed {
					items[i] = item
				}
				itemsMu.Unlock()
				return
			}
			item.OK = true
			item.Row = &row
			// yt-dlp 行现在用 provider（YouTube/Bilibili/...）做 source；
			// 旧源行保持原来的 source key。
			if strings.TrimSpace(row.Source) != "" {
				item.Source = row.Source
			}
			// 只以第一条做重复判断；清单由后续 /api/scrape 统一入库。
			tk, tokenOK := byToken[row.Token]
			if !tokenOK {
				tk, tokenOK = byTokenLower[strings.ToLower(row.Token)]
			}
			if tokenOK {
				item.Duplicate, item.DuplicateToken = true, tk
			} else if uid := model.MediaUID(row.Source, row.SourceID, row.Token); uid != "" {
				if tk, ok := byUID[strings.ToLower(uid)]; ok {
					item.Duplicate, item.DuplicateToken = true, tk
				}
			}
			if !item.Duplicate {
				for _, u := range []string{row.URL, row.PageURL} {
					if u = strings.TrimSpace(strings.ToLower(u)); u != "" {
						if tk, ok := byURL[u]; ok {
							item.Duplicate, item.DuplicateToken = true, tk
							break
						}
					}
				}
			}
			item.Probed, item.Online, item.Size, item.ContentType, item.Mode, item.Range, item.ProbeError = s.probeLinkMedia(ctx, target, row)
			itemsMu.Lock()
			if !itemsClosed {
				items[i] = item
			}
			itemsMu.Unlock()
		}(i, target)
	}
	// 单个链接卡住时不能让整个预览永远不返回：最多等到 ctx 超时（90s），
	// 再把没跑完的条目标成「预览超时」。之后的迟到结果直接丢弃。
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	itemsMu.Lock()
	itemsClosed = true
	for i := range items {
		if !items[i].OK && items[i].Error == "" {
			items[i].Error = "预览超时"
		}
	}
	itemsMu.Unlock()
	batch := "lb-" + time.Now().Format("20060102-150405")
	candidates := make([]model.LinkCandidate, 0, len(items))
	for _, item := range items {
		status := "pending"
		if !item.OK {
			status = "failed"
		}
		c := model.LinkCandidate{
			BatchID: batch, URL: item.URL, Source: item.Source,
			Size: item.Size, ContentType: item.ContentType, Mode: item.Mode,
			Online: item.Online, Range: item.Range, ProbeError: item.ProbeError,
			Error: item.Error, Status: status,
		}
		if item.Row != nil {
			c.Title, c.PageURL, c.MediaURL = item.Row.Title, item.Row.PageURL, item.Row.URL
			c.Token, c.UID = item.Row.Token, model.MediaUID(item.Row.Source, item.Row.SourceID, item.Row.Token)
		}
		candidates = append(candidates, c)
	}
	if saved, err := s.st.UpsertLinkCandidates(candidates); err == nil {
		for i := range saved {
			items[i].ID, items[i].BatchID, items[i].Status = saved[i].ID, saved[i].BatchID, saved[i].Status
		}
	} else {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "保存链接收件箱失败: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "batchId": batch, "items": items})
}

// downloadKindForURL 按地址判断下载方式（HLS 还是普通 HTTP）。
func downloadKindForURL(raw string) string {
	if strings.Contains(strings.ToLower(raw), ".m3u8") {
		return "hls"
	}
	return "http"
}

// runScrapeURLs 处理「链接抓取」：逐个链接抓取，最后一次性入库。
func (s *Server) runScrapeURLs(ctx context.Context, j *scrapeJob, targets []linkTarget, skipDeleted bool, picks map[string]string) {
	runID := time.Now().Format("20060102-150405") + "-" + sanitizeName(j.Source) + "-url"
	j.logf("run=%s source=%s urls=%d", runID, j.Source, len(targets))

	var rows []model.Row
	type playlistBatch struct {
		name string
		rows []model.Row
	}
	var playlists []playlistBatch
	failures := 0
	var firstErr error
	var okURLs, failedURLs []string

	for i, target := range targets {
		if err := ctx.Err(); err != nil {
			j.finish(err)
			return
		}
		j.logf("[%d/%d] %s", i+1, len(targets), target.URL)
		// 单条链接最多解析 3 分钟：某个站点一直不返回时不能把整批任务挂死。
		linkCtx, linkCancel := context.WithTimeout(ctx, 3*time.Minute)
		got, playlistName, usedFallback, err := s.scrapeTarget(linkCtx, target)
		linkCancel()
		if usedFallback {
			j.logf("源解析失败，已自动用 yt-dlp 重试: %s", target.URL)
		}
		if err != nil {
			failures++
			failedURLs = append(failedURLs, target.URL)
			if firstErr == nil {
				firstErr = err
			}
			j.logf("链接抓取失败 %s: %v", target.URL, err)
			if s.srcMgr != nil {
				s.srcMgr.RecordResult(target.Source, err)
			}
			j.progress(i+1, len(targets))
			continue
		}
		okURLs = append(okURLs, target.URL)
		// 预览里手动换过播放地址时，用用户选的那个入库。
		if pick := strings.TrimSpace(picks[target.URL]); pick != "" {
			for i := range got {
				got[i].URL = pick
				got[i].DownloadKind = downloadKindForURL(pick)
			}
			j.logf("使用预览里选定的播放地址: %s", pick)
		}
		if !usedFallback && s.srcMgr != nil {
			s.srcMgr.RecordResult(target.Source, nil)
		}
		rows = append(rows, got...)
		if playlistName != "" {
			playlists = append(playlists, playlistBatch{name: playlistName, rows: got})
		}
		j.progress(i+1, len(targets))
	}

	if len(rows) == 0 {
		err := firstErr
		if err == nil {
			err = fmt.Errorf("没有抓取到任何条目")
		}
		_ = s.st.SetLinkCandidateStatusByURLs(failedURLs, "failed")
		j.logf("%v", err)
		s.writeScrapeDiag(runID, j, nil, "failed", err.Error(), 0, 0, 0)
		j.finish(err)
		return
	}
	for i := range rows {
		// yt-dlp 解析出的行保留 ytdlp 来源；只有网页兜底结果归一到 other。
		if rows[i].Source == "other" || (rows[i].Source == "web" && j.Source == "other") {
			rows[i].Source = "other"
			rows[i].Site = "other"
			if strings.HasPrefix(rows[i].Token, "web@") {
				rows[i].Token = "other@" + strings.TrimPrefix(rows[i].Token, "web@")
			}
		}
	}
	added, updated, skipped, addedTokens, mergeErr := s.applyScrape(rows, skipDeleted)
	if mergeErr != nil {
		_ = s.st.SetLinkCandidateStatusByURLs(append(append([]string{}, okURLs...), failedURLs...), "failed")
		j.logf("入库失败: %v", mergeErr)
		s.writeScrapeDiag(runID, j, rows, "failed", mergeErr.Error(), added, updated, skipped)
		j.finish(mergeErr)
		return
	}
	_ = s.st.SetLinkCandidateStatusByURLs(okURLs, "added")
	_ = s.st.SetLinkCandidateStatusByURLs(failedURLs, "failed")
	for _, p := range playlists {
		s.attachPlaylistCollection(p.name, p.rows)
	}
	j.mu.Lock()
	j.Added, j.Updated, j.Skipped = added, updated, skipped
	j.Failed = failures
	j.AddedTokens = addedTokens
	j.Total, j.Done = len(targets), len(targets)
	j.mu.Unlock()
	j.logf("完成: 链接 %d，新增 %d，更新 %d，跳过 %d，失败 %d", len(targets), added, updated, skipped, failures)
	s.writeScrapeDiag(runID, j, rows, "ok", "", added, updated, skipped)
	j.finish(nil)
	s.logbuf.Add("scrape", fmt.Sprintf("链接抓取完成：%d 条链接 / %d 条记录", len(targets), len(rows)))
}

// handleRefreshURL 重新解析选中条目的播放地址（签名过期时用）。
func (s *Server) handleRefreshURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"})
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	if len(body.Tokens) > 20 {
		body.Tokens = body.Tokens[:20]
		s.logbuf.Add("refresh", "一次最多刷新 20 条")
	}

	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	now := time.Now().Format("2006-01-02 15:04:05")
	refreshed, failed := 0, 0
	var errs []string
	for _, tk := range body.Tokens {
		tk = s.st.ResolveToken(tk)
		row, ok := findRow(rows, tk)
		if !ok {
			errs = append(errs, tk+": 台账里没有")
			failed++
			continue
		}
		src, ok := s.reg.Get(row.Source)
		if !ok && strings.EqualFold(row.DownloadKind, "ytdlp") {
			src, ok = s.reg.Get("ytdlp")
		}
		if !ok {
			errs = append(errs, tk+": 源未启用")
			failed++
			continue
		}
		changed := false
		if us, ok := src.(source.URLScraper); ok && row.PageURL != "" {
			if nr, err := us.ScrapeURL(ctx, row.PageURL); err == nil {
				mergeScraped(&row, nr, now)
				changed = true
			} else {
				errs = append(errs, tk+": "+err.Error())
			}
		} else if ref, ok := src.(source.Refresher); ok {
			if nr, err := ref.Refresh(ctx, row); err == nil {
				mergeScraped(&row, nr, now)
				changed = true
			} else {
				errs = append(errs, tk+": "+err.Error())
			}
		}
		if dr, ok := src.(source.DownloadResolver); ok {
			spec, err := dr.Resolve(ctx, row)
			if err != nil {
				errs = append(errs, tk+": "+err.Error())
			} else {
				row.URL = spec.URL
				row.DownloadKind = spec.Mode
				if b, err := json.Marshal(spec.Headers); err == nil {
					row.DownloadHeaders = string(b)
				}
				changed = true
			}
		}
		if !changed {
			failed++
			if len(errs) == 0 || len(errs) < 20 {
				errs = append(errs, tk+": 源不支持刷新")
			}
			continue
		}
		if err := s.st.UpsertRows([]model.Row{row}); err != nil {
			errs = append(errs, tk+": "+err.Error())
			failed++
			continue
		}
		s.ReloadRow(row.Token)
		refreshed++
	}
	if refreshed > 0 {
		s.logbuf.Add("refresh", fmt.Sprintf("刷新地址 %d 条", refreshed))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "refreshed": refreshed, "failed": failed, "errors": errs,
	})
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

// handleJobCancel 取消当前抓取。
func (s *Server) handleJobCancel(w http.ResponseWriter, r *http.Request) {
	s.jobMu.Lock()
	j := s.job
	s.jobMu.Unlock()
	if j == nil || !j.isRunning() {
		bad(w, "没有正在运行的抓取任务")
		return
	}
	j.mu.Lock()
	cancel := j.Cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.logbuf.Add("scrape", "已请求取消抓取")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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

func hasCap(caps []string, want string) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

func hasRank(ranks []source.Rank, key string) bool {
	for _, r := range ranks {
		if r.Key == key {
			return true
		}
	}
	return false
}
