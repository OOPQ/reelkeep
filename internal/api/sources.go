package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

// SourceLister 返回内置解析器列表。
type SourceLister interface {
	List() []rule.ItemView
	// Catalog 返回不含凭据的元数据，供来源选择器使用。
	Catalog() []rule.ItemView
}

// SourceLookup 按 id 取内置解析器定义。
type SourceLookup interface {
	Package(id string) (*rule.Package, bool)
}

type SourceLifecycle interface {
	SetEnabled(id string, on bool) error
	RecordResult(id string, err error)
	// RecordHealth 记录最近一次健康检查的延迟（成功时调用）。
	RecordHealth(id string, latency time.Duration)
}

type SourceAuthManager interface {
	SetAuth(id, cookie string) error
	ClearAuth(id string) error
	Cookie(id string) string
	TestAuth(ctx context.Context, id string) (bool, string, error)
}

type SourceRuntimeFactory interface {
	NewFetcher(p *rule.Package) (rule.Fetcher, error)
	Proxy() netproxy.Config
	SetProxy(netproxy.Config)
}

// SourceManager 是启动时注入的内置解析器管理器。
type SourceManager interface {
	SourceLister
	SourceLookup
	SourceLifecycle
	SourceAuthManager
	SourceRuntimeFactory
}

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "内置解析器未启用")
		return
	}
	items := s.srcMgr.List()
	if items == nil {
		items = []rule.ItemView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

// handleListSources 返回列表源摘要（供榜单/平台使用）。
func (s *Server) handleListSources(w http.ResponseWriter, r *http.Request) {
	items := s.reg.ListSources()
	if items == nil {
		items = []source.ListSourceInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleSourceEnable(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "内置解析器未启用")
		return
	}
	var body struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if err := s.srcMgr.SetEnabled(body.ID, body.Enabled); err != nil {
		bad(w, err.Error())
		return
	}
	if !body.Enabled && s.rank != nil {
		disabled := false
		_ = s.rank.SetSourceCharts(body.ID, &disabled, nil)
	} else if body.Enabled {
		if pkg, ok := s.srcMgr.Package(body.ID); ok {
			s.syncSourceCharts(pkg)
		}
	}
	s.logbuf.Add("source", map[bool]string{true: "启用内置解析器 ", false: "禁用内置解析器 "}[body.Enabled]+body.ID)
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleSourceTest 跑一次小规模抓取，只回预览、不写库。
func (s *Server) handleSourceTest(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "内置解析器未启用")
		return
	}
	var body struct {
		ID      string `json:"id"`
		Rank    string `json:"rank"`
		Limit   int    `json:"limit"`
		Resolve bool   `json:"resolve"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	pkg, ok := s.srcMgr.Package(body.ID)
	if !ok {
		bad(w, "没有这个内置解析器："+body.ID)
		return
	}
	limit := body.Limit
	if limit <= 0 {
		limit = 3
	}
	if limit > 10 {
		limit = 10
	}
	scrape, resolver, err := s.sourceForTest(pkg)
	if err != nil {
		bad(w, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var rows []model.Row
	err = scrape.Scrape(ctx, sourceRequest(pkg, body.Rank, limit), func(r model.Row) error {
		rows = append(rows, r)
		return nil
	})
	if err != nil {
		s.srcMgr.RecordResult(pkg.ID, err)
		code := rule.CodeFor(err)
		if code == "" {
			code = "source_failed"
		}
		badCode(w, code, "测试失败："+err.Error())
		return
	}
	s.srcMgr.RecordResult(pkg.ID, nil)

	type preview struct {
		Token    string `json:"token"`
		Title    string `json:"title"`
		Playable string `json:"playable"`
		Cover    string `json:"cover"`
		Duration string `json:"duration"`
		Res      string `json:"res"`
	}
	out := make([]preview, 0, len(rows))
	for _, r := range rows {
		out = append(out, preview{
			Token: r.Token, Title: r.Title, Playable: r.URL,
			Cover: r.CoverURL, Duration: r.Duration, Res: r.Res,
		})
	}
	resp := map[string]any{"ok": true, "count": len(out), "rows": out}
	if body.Resolve {
		resolved := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			if resolver == nil {
				continue
			}
			spec, serr := resolver.Resolve(ctx, r)
			item := map[string]any{"token": r.Token}
			if serr != nil {
				item["error"] = serr.Error()
			} else {
				item["url"] = spec.URL
				item["mode"] = spec.Mode
				item["headers"] = spec.Headers
				item["refreshOn410"] = spec.RefreshOn410
			}
			resolved = append(resolved, item)
		}
		resp["resolved"] = resolved
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) syncSourceCharts(p *rule.Package) {
	if p == nil || s.rank == nil || len(p.List.Ranks) == 0 {
		return
	}
	if s.reg != nil {
		if _, ok := s.reg.Manifest(p.ID); !ok {
			return
		}
	}
	_ = s.rank.SyncSourceCharts(p.ID, p.Name, p.ID, p.List.Ranks)
}

func (s *Server) sourceForTest(pkg *rule.Package) (source.Source, source.DownloadResolver, error) {
	fetcher, err := s.srcMgr.NewFetcher(pkg)
	if err != nil {
		return nil, nil, err
	}
	rs := rule.New(pkg, fetcher)
	return rs, rs, nil
}

// sourceRequest 组装一个最小的抓取请求。
func sourceRequest(pkg *rule.Package, rank string, limit int) source.ScrapeRequest {
	return source.ScrapeRequest{
		Rank:     rank,
		Pages:    []int{1},
		Limit:    limit,
		PageSize: maxInt(limit, pkg.List.PageSize),
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (s *Server) authItem(id string) (rule.ItemView, bool) {
	if s.srcMgr == nil {
		return rule.ItemView{}, false
	}
	for _, it := range s.srcMgr.List() {
		if strings.EqualFold(it.ID, id) {
			return it, true
		}
	}
	return rule.ItemView{}, false
}

// handleSourceTestAll 并发测试一个源的所有榜单，只回报每条榜单抓到多少/报错。
func (s *Server) handleSourceTestAll(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "内置解析器未启用")
		return
	}
	var body struct {
		ID    string `json:"id"`
		Limit int    `json:"limit"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	pkg, ok := s.srcMgr.Package(body.ID)
	if !ok {
		bad(w, "没有这个内置解析器："+body.ID)
		return
	}
	if len(pkg.List.Ranks) == 0 {
		bad(w, "这个内置解析器没有榜单")
		return
	}
	limit := body.Limit
	if limit <= 0 {
		limit = 1
	}
	if limit > 3 {
		limit = 3
	}
	scrape, resolver, err := s.sourceForTest(pkg)
	if err != nil {
		bad(w, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	type rankResult struct {
		Rank        string `json:"rank"`
		Label       string `json:"label"`
		OK          bool   `json:"ok"`
		Count       int    `json:"count"`
		ListURL     string `json:"listURL"`
		ListOK      bool   `json:"listOK"`
		DetailOK    bool   `json:"detailOK"`
		CoverOK     bool   `json:"coverOK"`
		ResolveOK   bool   `json:"resolveOK"`
		ResolveURL  string `json:"resolveURL,omitempty"`
		ContentType string `json:"contentType,omitempty"`
		MediaOK     bool   `json:"mediaOK"`
		MediaError  string `json:"mediaError,omitempty"`
		Mode        string `json:"mode,omitempty"`
		LatencyMs   int64  `json:"latencyMs,omitempty"`
		Code        string `json:"code,omitempty"`
		Error       string `json:"error,omitempty"`
	}
	results := make([]rankResult, len(pkg.List.Ranks))
	sem := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for i, rank := range pkg.List.Ranks {
		wg.Add(1)
		go func(i int, rank source.Rank) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res := rankResult{Rank: rank.Key, Label: rank.Label, ListURL: pkg.ListURL(rank.Key, 1)}
			var rows []model.Row
			start := time.Now()
			serr := scrape.Scrape(ctx, sourceRequest(pkg, rank.Key, limit), func(row model.Row) error {
				rows = append(rows, row)
				return nil
			})
			res.LatencyMs = time.Since(start).Milliseconds()
			res.Count = len(rows)
			res.ListOK = serr == nil
			if serr != nil {
				res.Error = serr.Error()
				res.Code = rule.CodeFor(serr)
				results[i] = res
				return
			}
			if len(rows) == 0 {
				res.Error = "列表页没有可入库条目（可能选择器/详情地址失效）"
				results[i] = res
				return
			}
			for _, row := range rows {
				if row.URL != "" && row.Title != "" {
					res.DetailOK = true
				}
				if row.CoverURL != "" {
					res.CoverOK = true
				} else if cv, ok := any(scrape).(source.Coverer); ok {
					if u, err := cv.Cover(ctx, row); err == nil && u != "" {
						res.CoverOK = true
					}
				}
				if resolver == nil {
					continue
				}
				spec, rerr := resolver.Resolve(ctx, row)
				if rerr != nil {
					if res.Error == "" {
						res.Error = "下载地址解析失败: " + rerr.Error()
					}
					continue
				}
				if spec.URL != "" {
					res.ResolveOK = true
					res.ResolveURL = spec.URL
					res.Mode = spec.Mode
					res.MediaOK = true
					if prober, ok := resolver.(interface {
						ProbeMedia(context.Context, string) (source.MediaProbe, error)
					}); ok {
						mp, perr := prober.ProbeMedia(ctx, spec.URL)
						res.ContentType = mp.ContentType
						res.MediaOK = mp.Media
						if perr != nil {
							// DNS/代理/超时不是“地址是页面”的证据；保留解析结果并单独提示探测失败。
							res.MediaOK = true
							res.MediaError = perr.Error()
						}
					}
				}
			}
			res.OK = res.ListOK && res.DetailOK && res.ResolveOK && res.MediaOK
			if !res.DetailOK && res.Error == "" {
				res.Error = "详情页没有解析到标题/播放地址"
			}
			if !res.ResolveOK && res.Error == "" {
				res.Error = "没有得到可用的下载地址"
			}
			if res.ResolveOK && !res.MediaOK && res.MediaError != "" && res.Error == "" {
				res.Error = "媒体探测失败: " + res.MediaError
			} else if res.ResolveOK && !res.MediaOK && res.Error == "" {
				res.Error = "解析地址返回的不是音视频（Content-Type: " + res.ContentType + "）"
			}
			results[i] = res
		}(i, rank)
	}
	wg.Wait()
	passed := 0
	for _, res := range results {
		if res.OK {
			passed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "id": pkg.ID, "passed": passed, "total": len(results), "results": results,
	})
}

// handleSourceStats 返回各源进程内的请求计数（2xx/拦截/挑战/失败）。
func (s *Server) handleSourceStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": rule.StatsSnapshot()})
}

// handleSourceHealth 并发跑一次健康检查（GET baseUrl），返回延迟与稳定错误码。
func (s *Server) handleSourceHealth(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "内置解析器未启用")
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &body); err != nil {
			badJSON(w)
			return
		}
	}
	var ids []string
	if id := strings.TrimSpace(body.ID); id != "" {
		ids = []string{id}
	} else {
		for _, it := range s.srcMgr.List() {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) > 16 {
		bad(w, "一次最多检查 16 个源")
		return
	}

	type healthResult struct {
		ID        string `json:"id"`
		OK        bool   `json:"ok"`
		LatencyMs int64  `json:"latencyMs"`
		CheckedAt string `json:"checkedAt"`
		Code      string `json:"code,omitempty"`
		Error     string `json:"error,omitempty"`
	}
	results := make([]healthResult, len(ids))
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res := healthResult{ID: id, CheckedAt: time.Now().Format("2006-01-02 15:04:05")}
			pkg, ok := s.srcMgr.Package(id)
			if !ok {
				res.Code = "not_found"
				res.Error = "没有这个内置解析器"
				results[i] = res
				return
			}
			src, _, err := s.sourceForTest(pkg)
			if err != nil {
				res.Code = "source_failed"
				res.Error = err.Error()
				results[i] = res
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			defer cancel()
			start := time.Now()
			herr := src.HealthCheck(ctx)
			latency := time.Since(start)
			res.LatencyMs = latency.Milliseconds()
			res.OK = herr == nil
			if herr != nil {
				res.Code = rule.CodeFor(herr)
				res.Error = herr.Error()
			} else {
				s.srcMgr.RecordHealth(pkg.ID, latency)
			}
			results[i] = res
		}(i, id)
	}
	wg.Wait()
	passed := 0
	for _, res := range results {
		if res.OK {
			passed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "passed": passed, "total": len(results), "items": results,
	})
}
