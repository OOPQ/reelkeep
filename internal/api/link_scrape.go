package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// pickLinkSource 把链接归类到源：先按 host 匹配，同 host 多源时用解析器声明的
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
		for _, m := range s.reg.AllManifests() {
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
				// 没写 linkMatch 的解析器：按榜单路径的静态前缀猜一次。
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

type linkTarget struct {
	URL      string
	Source   string
	Src      source.Source
	AllowWeb bool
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
func (s *Server) resolveLinkTargets(urls []string, explicit string, allowWeb bool) ([]linkTarget, string, error) {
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
		if m, found := s.reg.Manifest(srcKey); found && !m.Enabled && m.Origin == "builtin" {
			return nil, "", fmt.Errorf("链接 %s：站点对应的内置源 %s 已停用，请在「设置 → 内置解析器」启用后再试", raw, srcKey)
		}
		if _, ok := src.(source.URLScraper); !ok {
			return nil, "", fmt.Errorf("链接 %s：源 %s 不支持链接抓取", raw, srcKey)
		}
		if !hasCap(src.Capabilities(), "scrape") {
			return nil, "", fmt.Errorf("链接 %s：源 %s 不支持抓取", raw, srcKey)
		}
		targets = append(targets, linkTarget{URL: raw, Source: srcKey, Src: src, AllowWeb: allowWeb})
		switch {
		case common == "":
			common = srcKey
		case common != srcKey:
			common = "url"
		}
	}
	return targets, common, nil
}

// runScrapeURLs 处理「链接抓取」：逐个链接抓取，最后一次性入库。
func (s *Server) runScrapeURLs(ctx context.Context, j *scrapeJob, targets []linkTarget, skipDeleted, download bool) {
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
	// 保留实际解析器给出的 source/engine；不要再把所有网页兜底改写成 other。
	items, skipped, mergeErr := s.stageInboxItems(rows, "url", runID, "", "", "")
	if mergeErr != nil {
		_ = s.st.SetLinkCandidateStatusByURLs(append(append([]string{}, okURLs...), failedURLs...), "failed")
		j.logf("写入待入库失败: %v", mergeErr)
		s.writeScrapeDiag(runID, j, rows, "failed", mergeErr.Error(), 0, 0, skipped)
		j.finish(mergeErr)
		return
	}
	applied, queued, downloadFailed := 0, 0, 0
	if download && len(items) > 0 {
		var appliedTokens []string
		var applyErr error
		applied, _, _, _, appliedTokens, applyErr = s.applyInboxItems(items)
		if applyErr != nil {
			j.logf("入库失败: %v", applyErr)
		} else if len(appliedTokens) > 0 {
			res := s.enqueueDownloadTokens(appliedTokens, "", "", nil)
			queued, downloadFailed = res.Started, len(res.Errors)
		}
	}
	_ = s.st.SetLinkCandidateStatusByURLs(okURLs, "pending")
	_ = s.st.SetLinkCandidateStatusByURLs(failedURLs, "failed")
	_ = playlists
	staged := len(items)
	j.mu.Lock()
	j.Added, j.Updated, j.Staged, j.Skipped = applied, 0, staged, skipped
	j.Failed = failures + downloadFailed
	j.Total, j.Done = len(targets), len(targets)
	j.mu.Unlock()
	j.logf("完成: 链接 %d，待入库 %d，入库 %d，入队 %d，跳过 %d，失败 %d", len(targets), staged, applied, queued, skipped, failures+downloadFailed)
	s.writeScrapeDiag(runID, j, rows, "ok", "", applied, 0, skipped)
	j.finish(nil)
	s.logbuf.Add("scrape", fmt.Sprintf("链接抓取完成：%d 条链接，待入库 %d，入库 %d，入队 %d", len(targets), staged, applied, queued))
}

// handleRefreshURL 重新解析选中条目的播放地址（签名过期时用）。
func (s *Server) handleRefreshURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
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
		if _, ok := src.(source.DownloadResolver); ok {
			spec, err := s.reg.ResolveDownload(ctx, row)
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
