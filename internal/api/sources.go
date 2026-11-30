package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

// 源包能力按用途拆分，避免 handler 依赖一个 17 方法的“大接口”。
type SourceLister interface {
	List() []rule.ItemView
	IsBuiltin(id string) bool
}

type SourceImporter interface {
	Import(data []byte, overwrite bool) (*rule.Package, error)
	ImportBundle(data []byte, overwrite bool) (*rule.Package, error)
}

type SourceLifecycle interface {
	SetEnabled(id string, on bool) error
	Remove(id string) error
	RecordResult(id string, err error)
	NativeVersions(id string) []string
	RollbackNative(id, version string) (*rule.Package, error)
}

type SourcePackageReader interface {
	Package(id string) (*rule.Package, bool)
	Export(id string) ([]byte, error)
}

type SourceAuthManager interface {
	SetAuth(id, cookie string) error
	ClearAuth(id string) error
	Cookie(id string) string
	TestAuth(ctx context.Context, id string) (bool, string, error)
}

type SourceRuntimeFactory interface {
	NewFetcher(p *rule.Package) (rule.Fetcher, error)
	Proxy() string
	SetProxy(string)
}

// SourceManager 保留组合接口，供启动注入；新代码优先依赖上面的窄接口。
type SourceManager interface {
	SourceLister
	SourceImporter
	SourceLifecycle
	SourcePackageReader
	SourceAuthManager
	SourceRuntimeFactory
}

// handleSourcePackage 返回安装包里保存的完整 JSON（不是列表摘要）。
func (s *Server) handleSourcePackage(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		bad(w, "缺少 id")
		return
	}
	pkg, ok := s.srcMgr.Package(id)
	if !ok {
		bad(w, "源不存在: "+id)
		return
	}
	b, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "package": json.RawMessage(b)})
}

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	items := s.srcMgr.List()
	if items == nil {
		items = []rule.ItemView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

// handleListSources 返回 v2 列表源摘要（旧源目前以 legacy 形式出现）。
func (s *Server) handleListSources(w http.ResponseWriter, r *http.Request) {
	items := s.reg.ListSources()
	if items == nil {
		items = []source.ListSourceInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleSourceBundleImport(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "1" || r.URL.Query().Get("overwrite") == "true"
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<20))
	if err != nil {
		bad(w, "读取源包失败")
		return
	}
	p, err := s.srcMgr.ImportBundle(raw, overwrite)
	if err != nil {
		bad(w, err.Error())
		return
	}
	s.syncSourceCharts(p)
	s.logbuf.Add("source", "导入原生源 "+p.ID+" v"+p.Version)
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "source": map[string]any{
			"id": p.ID, "name": p.Name, "version": p.Version,
			"runtime": p.Extractor.Runtime, "capabilities": p.Capabilities, "ranks": p.List.Ranks,
		},
	})
}

func (s *Server) handleSourceImport(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	var body struct {
		Data      string `json:"data"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	p, err := s.srcMgr.Import([]byte(body.Data), body.Overwrite)
	if err != nil {
		writeAPIErrorExtra(w, http.StatusOK, errInvalidRequest, err.Error(), false, map[string]any{"exists": isExists(err)})
		return
	}
	s.syncSourceCharts(p)
	s.logbuf.Add("source", "导入源 "+p.ID+" v"+p.Version)
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"source": map[string]any{
			"id": p.ID, "name": p.Name, "version": p.Version,
			"capabilities": p.Capabilities, "ranks": p.List.Ranks,
		},
	})
}

func isExists(err error) bool {
	return err != nil && strings.Contains(err.Error(), rule.ErrExists.Error())
}

func (s *Server) handleSourceEnable(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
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
	s.logbuf.Add("source", map[bool]string{true: "启用源 ", false: "禁用源 "}[body.Enabled]+body.ID)
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSourceVersions(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		bad(w, "缺少 id")
		return
	}
	versions := s.srcMgr.NativeVersions(id)
	if versions == nil {
		versions = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "versions": versions})
}

func (s *Server) handleSourceRollback(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	var body struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if err := decodeJSON(r, &body); err != nil || body.ID == "" || body.Version == "" {
		bad(w, "id/version 必填")
		return
	}
	p, err := s.srcMgr.RollbackNative(body.ID, body.Version)
	if err != nil {
		bad(w, err.Error())
		return
	}
	s.syncSourceCharts(p)
	s.logbuf.Add("source", "回滚原生源 "+p.ID+" v"+p.Version)
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": p.Version})
}

func (s *Server) handleSourceRestore(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	pkg, ok := s.srcMgr.Package(body.ID)
	if !ok {
		bad(w, "源不存在: "+body.ID)
		return
	}
	data, err := os.ReadFile(pkg.Path() + ".bak")
	if err != nil {
		bad(w, "没有可恢复的上一版")
		return
	}
	p, err := s.srcMgr.Import(data, true)
	if err != nil {
		bad(w, "恢复失败: "+err.Error())
		return
	}
	s.syncSourceCharts(p)
	s.logbuf.Add("source", "恢复源上一版 "+p.ID+" v"+p.Version)
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": p.Version})
}

func (s *Server) handleSourceRemove(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if err := s.srcMgr.Remove(body.ID); err != nil {
		bad(w, err.Error())
		return
	}
	if s.rank != nil {
		_ = s.rank.HideSourceCharts(body.ID)
	}
	s.logbuf.Add("source", "删除源 "+body.ID)
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSourceExport(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
		return
	}
	id := r.URL.Query().Get("id")
	data, err := s.srcMgr.Export(id)
	if err != nil {
		bad(w, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+id+`.json"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// handleSourceTest 跑一次小规模抓取，只回预览、不写库。
func (s *Server) handleSourceTest(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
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
		bad(w, "没有这个源："+body.ID)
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
		bad(w, "测试失败："+err.Error())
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
	if pkg.IsNative() {
		src, ok := s.reg.Get(pkg.ID)
		if !ok {
			return nil, nil, fmt.Errorf("原生源未启用或未加载：%s", pkg.ID)
		}
		resolver, _ := src.(source.DownloadResolver)
		return src, resolver, nil
	}
	fetcher, err := s.srcMgr.NewFetcher(pkg)
	if err != nil {
		return nil, nil, err
	}
	rs := rule.New(pkg, fetcher)
	return rs, rs, nil
}

// sourceRequest 组一个最小的抓取请求。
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

// ---------- 登录凭据 ----------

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

// handleSourceTestAll 并发测试一个源的所有榜单，只回每条榜单抓到多少/报错。
func (s *Server) handleSourceTestAll(w http.ResponseWriter, r *http.Request) {
	if s.srcMgr == nil {
		bad(w, "源管理器未启用")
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
		bad(w, "没有这个源："+body.ID)
		return
	}
	if len(pkg.List.Ranks) == 0 {
		bad(w, "这个源没有榜单")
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
		Rank      string `json:"rank"`
		Label     string `json:"label"`
		OK        bool   `json:"ok"`
		Count     int    `json:"count"`
		ListURL   string `json:"listURL"`
		ListOK    bool   `json:"listOK"`
		DetailOK  bool   `json:"detailOK"`
		CoverOK   bool   `json:"coverOK"`
		ResolveOK bool   `json:"resolveOK"`
		Mode      string `json:"mode,omitempty"`
		Error     string `json:"error,omitempty"`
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
			serr := scrape.Scrape(ctx, sourceRequest(pkg, rank.Key, limit), func(row model.Row) error {
				rows = append(rows, row)
				return nil
			})
			res.Count = len(rows)
			res.ListOK = serr == nil
			if serr != nil {
				res.Error = serr.Error()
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
					res.Mode = spec.Mode
				}
			}
			res.OK = res.ListOK && res.DetailOK && res.ResolveOK
			if !res.DetailOK && res.Error == "" {
				res.Error = "详情页没有解析到标题/播放地址"
			}
			if !res.ResolveOK && res.Error == "" {
				res.Error = "没有得到可用的下载地址"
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
