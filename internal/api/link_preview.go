package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// scrapeTarget 自动选择解析方式：内置源优先，失败后只尝试 yt-dlp。
// 通用 web 只属于 auto/other 容器；已知站点不允许用网页解析猜广告候选。
func (s *Server) scrapeTarget(ctx context.Context, target linkTarget) (rows []model.Row, playlistName string, usedFallback bool, err error) {
	// 未勾选“允许网页兜底”时，未知站点只交给 yt-dlp，不允许通用网页解析。
	if target.Source == "other" && !target.AllowWeb {
		if ys, ok := s.reg.Get("ytdlp"); ok {
			if us, ok := ys.(source.URLScraper); ok {
				row, yerr := us.ScrapeURL(ctx, target.URL)
				if yerr != nil {
					return nil, "", false, yerr
				}
				return []model.Row{row}, "", false, nil
			}
		}
		return nil, "", false, fmt.Errorf("yt-dlp 不可用，且未允许网页解析兜底")
	}
	rows, playlistName, err = source.ScrapeOne(ctx, target.Src, target.URL)
	if err == nil && len(rows) > 0 {
		return rows, playlistName, false, nil
	}
	// other 是 auto 容器，它内部已经按 yt-dlp → web 顺序尝试过。
	if target.Source == "other" {
		return rows, playlistName, false, err
	}
	firstErr := err
	if ys, ok := s.reg.Get("ytdlp"); ok {
		if us, ok := ys.(source.URLScraper); ok {
			row, yerr := us.ScrapeURL(ctx, target.URL)
			if yerr == nil {
				s.logbuf.Add("scrape", "内置源解析失败，已自动用 yt-dlp 解析: "+target.URL)
				return []model.Row{row}, "", true, nil
			}
			s.logbuf.Add("scrape", "内置源和 yt-dlp 都失败: "+target.URL)
		}
	}
	if target.AllowWeb {
		if ws, ok := s.reg.Get("web"); ok {
			if wi, ok := ws.(source.URLScraper); ok {
				if row, werr := wi.ScrapeURL(ctx, target.URL); werr == nil {
					s.logbuf.Add("scrape", "已按用户勾选启用网页解析兜底: "+target.URL)
					return []model.Row{row}, "", true, nil
				}
			}
		}
	}
	if firstErr == nil {
		firstErr = fmt.Errorf("内置源不可用，且 yt-dlp 没有解析出内容")
	}
	return rows, playlistName, false, firstErr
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
	SourceLabel    string     `json:"sourceLabel,omitempty"`
	Engine         string     `json:"engine,omitempty"`
	Site           string     `json:"site,omitempty"`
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
			Text:    "这个站点命中了 yt-dlp 已移除的 OpenLoad/PhantomJS 分支；更新 yt-dlp 不会恢复。可尝试在设置里启用 yt-dlp 浏览器伪装或浏览器 Cookie，再更新到 nightly；仍失败请粘贴 m3u8/mp4 直链。",
			Actions: []string{"update_ytdlp"},
		}
	case has("unable to extract", "unsupported url", "no video formats", "requested format is not available", "nsig", "signature"):
		return &linkHint{
			Kind:    "ytdlp_outdated",
			Text:    "yt-dlp 没能提取到视频格式，可能是版本过期或站点改版。请先更新 yt-dlp 再重试；不要用网页里的广告视频地址兜底。",
			Actions: []string{"update_ytdlp"},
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
	spec, rerr := s.reg.ResolveDownload(ctx, row)
	if rerr != nil {
		errText = "解析地址失败: " + rerr.Error()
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

// linkSourceLabel 把 source key 变成可读来源；不改变实际 source。
func (s *Server) linkSourceLabel(sourceKey, site string) string {
	sourceKey = strings.TrimSpace(sourceKey)
	site = strings.TrimSpace(site)
	if m, ok := s.reg.Manifest(sourceKey); ok && strings.TrimSpace(m.Name) != "" {
		return m.Name
	}
	switch strings.ToLower(sourceKey) {
	case "", "other":
		return "自动识别"
	case "web":
		if site != "" {
			return "网页 · " + site
		}
		return "网页"
	}
	if label := identity.Label(sourceKey); label != "" && !strings.EqualFold(label, sourceKey) {
		return label
	}
	if site != "" {
		return site
	}
	return sourceKey
}

func (s *Server) handleLinkPreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL      string   `json:"url"`
		URLs     []string `json:"urls"`
		Source   string   `json:"source"`
		AllowWeb bool     `json:"allowWeb"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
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
	targets, _, err := s.resolveLinkTargets(urls, body.Source, body.AllowWeb)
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
			if source.SupportsPlaylist(target.Src) {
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
			// 实际解析器决定来源；yt-dlp 用 provider，内置源用源 key，web 兜底保留站点域名。
			if strings.TrimSpace(row.Source) != "" {
				item.Source = row.Source
			}
			item.Engine = row.Engine
			item.Site = row.Site
			item.SourceLabel = s.linkSourceLabel(item.Source, row.Site)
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
		internalError(w, "保存链接收件箱失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "batchId": batch, "items": items})
}
