package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// scrapeTarget 自动选择解析方式：内置解析器优先，失败且没有产出时自动回退 yt-dlp。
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
// 规则源只有在解析器定义里写了 playlist 段才算支持（否则按单条链接处理）。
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
		internalError(w, "保存链接收件箱失败: "+err.Error())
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
