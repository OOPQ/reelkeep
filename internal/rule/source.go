package rule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/theory/jsonpath"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// RuleSource 是 source.Source 的规则解释实现。
type RuleSource struct {
	pkg     *Package
	fetcher Fetcher
	http    *HTTPFetcher
}

// New 创建一个规则源。
func New(p *Package, f Fetcher) *RuleSource {
	rs := &RuleSource{pkg: p, fetcher: f}
	if hf, ok := f.(*HTTPFetcher); ok {
		rs.http = hf
	}
	return rs
}

// ID 返回源标识。
func (s *RuleSource) ID() string { return s.pkg.ID }

// Capabilities 返回能力列表。
func (s *RuleSource) Capabilities() []string { return s.pkg.Capabilities }

// HealthCheck 抓一次首页确认可达。
func (s *RuleSource) HealthCheck(ctx context.Context) error {
	_, err := s.fetcher.Get(ctx, s.pkg.BaseURL, s.headers(nil))
	return err
}

func (s *RuleSource) headers(extra map[string]string) map[string]string {
	out := make(map[string]string, len(s.pkg.Defaults.Headers)+len(extra))
	for k, v := range s.pkg.Defaults.Headers {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// Scrape 抓取一个榜单的若干页。
func (s *RuleSource) Scrape(ctx context.Context, req source.ScrapeRequest, emit func(model.Row) error) error {
	if !s.pkg.Has("scrape") {
		return fmt.Errorf("源 %s 不支持抓取", s.pkg.ID)
	}
	rank := req.Rank
	if rank == "" {
		rank = s.pkg.firstRank()
	}
	if !contains(s.pkg.rankKeys(), rank) {
		return fmt.Errorf("源 %s 没有榜单 %q（可用：%s）", s.pkg.ID, rank, strings.Join(s.pkg.rankKeys(), ", "))
	}
	pages := req.Pages
	auto := len(pages) == 0
	if auto {
		pages = []int{1}
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = s.pkg.List.PageSize
	}
	limit := req.Limit
	skip := req.Skip
	if skip < 0 {
		skip = 0
	}
	total := 0
	if limit > 0 {
		total = skip + limit
	}

	emitted := 0
	position := 0
	seen := map[string]bool{}
	var firstErr error
	detailWorkers := s.pkg.Defaults.DetailWorkers
	if req.DetailWorkers > 0 {
		detailWorkers = req.DetailWorkers
	}
	if detailWorkers <= 0 {
		detailWorkers = 4
	}
	if detailWorkers > 16 {
		detailWorkers = 16
	}
	for idx := 0; idx < len(pages); idx++ {
		page := pages[idx]
		listURL := s.pkg.ListURL(rank, page)
		body, err := s.fetcher.Get(ctx, listURL, s.headers(nil))
		if err != nil {
			if errors.Is(err, ErrNetwork) {
				return fmt.Errorf("抓取中断：列表页网络异常（%s）: %w", listURL, err)
			}
			return fmt.Errorf("列表页 %s: %w", listURL, err)
		}
		rows, err := s.parseList(body, listURL, rank, page, pageSize)
		if err != nil {
			return err
		}
		if req.Report != nil {
			req.Report.AddPage(len(rows))
			for _, r := range rows {
				req.Report.ObserveList(r)
			}
		}
		// 先按 token 去重、决定哪些条目需要详情，再并发抓详情，最后按列表顺序 emit。
		type candidate struct {
			row  model.Row
			need bool
		}
		cands := make([]candidate, 0, len(rows))
		pageStart := position
		for _, r := range rows {
			if total > 0 && position >= total {
				break
			}
			key := strings.ToLower(r.Token)
			if seen[key] {
				continue // 列表页里同一个条目可能出现多次（导航/推荐位）
			}
			// 范围按列表位置计算：即使条目最近抓过、不需要详情，也要占一个位置；
			// 否则增量模式下前面全是已知条目时，skip 永远减不完，目标条目会被一起跳过。
			seen[key] = true
			position++
			if skip > 0 {
				// 范围抓取：跳过前面的条目，不请求详情，节省时间。
				skip--
				continue
			}
			need := s.pkg.Detail != nil && (s.pkg.Detail.Always || r.URL == "")
			if need && req.KnownTokens != nil && req.KnownTokens[key] {
				need = false // 增量：最近抓过的条目不再打详情
			}
			if !need && r.URL == "" {
				continue
			}
			cands = append(cands, candidate{row: r, need: need})
		}

		results := make([]model.Row, len(cands))
		errs := make([]error, len(cands))
		for i := range cands {
			results[i] = cands[i].row
		}
		workers := detailWorkers
		if workers > len(cands) {
			workers = len(cands)
		}
		if workers > 1 {
			sem := make(chan struct{}, workers)
			var wg sync.WaitGroup
			for i := range cands {
				if !cands[i].need {
					continue
				}
				wg.Add(1)
				sem <- struct{}{}
				go func(i int) {
					defer wg.Done()
					defer func() { <-sem }()
					d, derr := s.detailFor(ctx, cands[i].row.SourceID, cands[i].row.PageURL)
					if derr != nil {
						errs[i] = derr
						return
					}
					r := cands[i].row
					mergeRow(&r, d)
					results[i] = r
				}(i)
			}
			wg.Wait()
		} else {
			for i := range cands {
				if !cands[i].need {
					continue
				}
				d, derr := s.detailFor(ctx, cands[i].row.SourceID, cands[i].row.PageURL)
				if derr != nil {
					errs[i] = derr
					continue
				}
				r := cands[i].row
				mergeRow(&r, d)
				results[i] = r
			}
		}

		// 详情页全部网络失败 / 全部被反爬拦截时直接中断本轮抓取，避免继续翻页空转。
		needed, netFails, challengeFails := 0, 0, 0
		var firstFatal error
		for i := range cands {
			if !cands[i].need {
				continue
			}
			needed++
			if errs[i] == nil {
				continue
			}
			switch {
			case errors.Is(errs[i], ErrNetwork):
				netFails++
				if firstFatal == nil {
					firstFatal = errs[i]
				}
			case errors.Is(errs[i], ErrChallenge):
				challengeFails++
				if firstFatal == nil {
					firstFatal = errs[i]
				}
			}
		}
		if needed > 0 && netFails == needed {
			return fmt.Errorf("抓取中断：详情页网络异常（%d/%d 失败）: %w", netFails, needed, firstFatal)
		}
		if needed > 0 && challengeFails == needed {
			return fmt.Errorf("抓取中断：详情页全部被反爬拦截（%d/%d），请稍后重试: %w", challengeFails, needed, firstFatal)
		}

		for i := range cands {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if req.Report != nil && cands[i].need {
				req.Report.ObserveDetail(results[i])
			}
			if errs[i] != nil {
				if firstErr == nil {
					firstErr = errs[i]
				}
				if results[i].URL == "" {
					continue // 没有播放地址的条目不入库（与旧版一致）
				}
			}
			r := results[i]
			if r.URL == "" {
				continue
			}
			r.Engine, r.Origin = "rule", "imported"
			if err := emit(r); err != nil {
				return err
			}
			emitted++
			if req.Progress != nil {
				req.Progress("details", emitted, 0)
			}
		}
		if auto {
			if total > 0 && position >= total {
				return nil
			}
			// 站点忽略 page 参数 / 本页没有新增任何列表位置时停止，避免死循环。
			// 本页即使全是「最近抓过」的已知条目，只要位置在前进就继续翻页到够数。
			if position == pageStart || page >= 2000 {
				if emitted == 0 && firstErr != nil {
					return firstErr
				}
				return nil
			}
			pages = append(pages, page+1)
		}
	}
	if emitted == 0 && firstErr != nil {
		return firstErr
	}
	return nil
}

func (s *RuleSource) parseList(body []byte, listURL, rank string, page, pageSize int) ([]model.Row, error) {
	pageURL, _ := url.Parse(listURL)
	if s.pkg.List.JSONLD != "" {
		doc, err := parseHTML(body)
		if err != nil {
			return nil, err
		}
		root, err := jsonLDObject(doc, s.pkg.List.JSONLD)
		if err != nil {
			return nil, err
		}
		items, err := selectJSONPath(root, s.pkg.List.JSONPath)
		if err != nil {
			return nil, err
		}
		return s.rowsFromJSON(items, pageURL, rank, page, pageSize)
	}
	if s.pkg.List.JSONPath != "" {
		var root any
		if err := json.Unmarshal(body, &root); err != nil {
			return nil, fmt.Errorf("列表接口不是 JSON: %w", err)
		}
		items, err := selectJSONPath(root, s.pkg.List.JSONPath)
		if err != nil {
			return nil, err
		}
		return s.rowsFromJSON(items, pageURL, rank, page, pageSize)
	}

	doc, err := parseHTML(body)
	if err != nil {
		return nil, err
	}
	var out []model.Row
	nodes := doc.Find(s.pkg.List.Item)
	nodes.EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		if len(out) >= pageSize {
			return false
		}
		fields, ferr := extractHTMLFields(doc, sel, s.pkg.List.Fields, pageURL)
		if ferr != nil {
			return true
		}
		r, rerr := s.rowFromFields(fields, pageURL, "")
		if rerr != nil {
			return true
		}
		r.Rank, r.Page = rank, strconv.Itoa(page)
		out = append(out, r)
		return true
	})
	return out, nil
}

func (s *RuleSource) rowsFromJSON(items []any, pageURL *url.URL, rank string, page, pageSize int) ([]model.Row, error) {
	var out []model.Row
	for _, item := range items {
		if len(out) >= pageSize {
			break
		}
		fields, err := extractJSONFields(item, s.pkg.List.Fields)
		if err != nil {
			return nil, err
		}
		r, err := s.rowFromFields(fields, pageURL, "")
		if err != nil {
			continue
		}
		r.Rank, r.Page = rank, strconv.Itoa(page)
		out = append(out, r)
	}
	return out, nil
}

func selectJSONPath(root any, expr string) ([]any, error) {
	p, err := jsonpath.Parse(expr)
	if err != nil {
		return nil, fmt.Errorf("列表 jsonPath: %w", err)
	}
	nodes := p.Select(root)
	if len(nodes) == 0 {
		return nil, fmt.Errorf("列表 jsonPath 没有匹配到任何项")
	}
	return nodes, nil
}

func (s *RuleSource) rowFromFields(fields map[string]string, pageURL *url.URL, nativeID string) (model.Row, error) {
	id := strings.TrimSpace(nativeID)
	if id == "" {
		id = strings.TrimSpace(firstOf(fields, "id", "sourceId"))
	}
	if id == "" {
		return model.Row{}, fmt.Errorf("缺少 id")
	}
	if !validNativeID(id) {
		return model.Row{}, fmt.Errorf("id 含非法字符: %q", id)
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	r := model.Row{
		Token:     s.pkg.ID + "@" + id,
		Status:    "new",
		Source:    s.pkg.ID,
		SourceID:  id,
		Site:      hostOf(s.pkg.BaseURL),
		Title:     firstOf(fields, "title", "name"),
		CoverURL:  firstOf(fields, "cover", "coverUrl"),
		URL:       firstOf(fields, "playable", "url", "playUrl"),
		PageURL:   firstOf(fields, "pageUrl", "page_url", "page"),
		Res:       fields["res"],
		Views:     fields["views"],
		Likes:     fields["likes"],
		Uploaded:  firstOf(fields, "uploaded", "uploadDate"),
		FileName:  "",
		FileSize:  "",
		FirstSeen: now,
		LastSeen:  now,
	}
	if r.PageURL == "" && pageURL != nil {
		r.PageURL = pageURL.String()
	}
	if s.pkg.Download != nil {
		r.DownloadKind = s.pkg.downloadKindFor(r.URL)
	} else {
		r.DownloadKind = "http"
	}
	if d := fields["duration"]; d != "" {
		secs, norm := toSeconds(d)
		r.Seconds = strconv.Itoa(secs)
		r.Duration = norm
		if r.Duration == "" {
			r.Duration = d
		}
	}
	if raw := extraFields(fields); raw != "" {
		r.Extra = raw
	}
	return r, nil
}

// Detail 抓一条详情。
func (s *RuleSource) Detail(ctx context.Context, id string) (model.Row, error) {
	if s.pkg.Detail == nil {
		return model.Row{}, fmt.Errorf("源 %s 没有 detail 段", s.pkg.ID)
	}
	return s.detailFor(ctx, id, "")
}

func (s *RuleSource) detailFor(ctx context.Context, id, pageURL string) (model.Row, error) {
	if s.pkg.Detail == nil {
		return model.Row{}, fmt.Errorf("源 %s 没有 detail 段", s.pkg.ID)
	}
	if !validNativeID(id) {
		return model.Row{}, fmt.Errorf("id 含非法字符: %q", id)
	}
	urls, err := s.pkg.DetailURLsFor(id, pageURL)
	if err != nil {
		return model.Row{}, err
	}
	var best model.Row
	var firstErr error
	for i, detailURL := range urls {
		pageRef, _ := url.Parse(detailURL)
		body, err := s.fetcher.Get(ctx, detailURL, s.headers(nil))
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("详情页 %s: %w", detailURL, err)
			}
			continue
		}
		doc, err := parseHTML(body)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		fields, err := extractDetailFields(doc, s.pkg.Detail.Fields, pageRef)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		// 有些站点（年龄确认、纯前端渲染）直连拿到的 HTML 里没有播放地址；
		// 只在最后一个候选上开浏览器，避免每个候选都渲染一次。
		if strings.TrimSpace(fields["playable"]) == "" && i == len(urls)-1 &&
			s.http != nil && s.pkg.Defaults.Render != "browser" && findBrowser() != "" {
			if b, rerr := s.http.Render(ctx, detailURL, s.headers(nil)); rerr == nil {
				if doc2, perr := parseHTML(b); perr == nil {
					if f2, ferr := extractDetailFields(doc2, s.pkg.Detail.Fields, pageRef); ferr == nil {
						for k, v := range f2 {
							if strings.TrimSpace(fields[k]) == "" {
								fields[k] = v
							}
						}
					}
				}
			}
		}
		if fields["pageUrl"] == "" && fields["page_url"] == "" {
			fields["pageUrl"] = detailURL
		}
		row, rerr := s.rowFromFields(fields, pageRef, id)
		if rerr != nil {
			if firstErr == nil {
				firstErr = rerr
			}
			continue
		}
		// 候选页解析到播放地址就立即返回；否则记住第一条可用的行（可能只有标题）。
		if row.URL != "" {
			return row, nil
		}
		if best.Token == "" {
			best = row
		}
	}
	if best.Token != "" {
		return best, nil
	}
	if firstErr != nil {
		return model.Row{}, firstErr
	}
	return model.Row{}, fmt.Errorf("源 %s 没有解析到详情页内容", s.pkg.ID)
}

// Refresh 重新解析一条记录的播放地址（签名过期时由下载器调用）。
func (s *RuleSource) Refresh(ctx context.Context, r model.Row) (model.Row, error) {
	if s.pkg.Detail == nil {
		return r, nil
	}
	nr, err := s.detailFor(ctx, r.SourceID, r.PageURL)
	if err != nil {
		return r, err
	}
	mergeRow(&r, nr)
	return r, nil
}

// idRegexes 收集 id 字段及其 alternatives 里的正则。
func idRegexes(fields map[string]Field) []string {
	id, ok := fields["id"]
	if !ok {
		return nil
	}
	var out []string
	var walk func(Field)
	walk = func(f Field) {
		if f.Regex != "" {
			out = append(out, f.Regex)
		}
		for _, alt := range f.Alternatives {
			walk(alt)
		}
	}
	walk(id)
	return out
}

// extractIDFromURL 依次尝试 id 字段的正则，返回第一个命中的原生 id。
func extractIDFromURL(fields map[string]Field, rawURL string) (string, bool) {
	for _, expr := range idRegexes(fields) {
		re, err := regexp.Compile(expr)
		if err != nil {
			continue
		}
		if m := re.FindStringSubmatch(rawURL); len(m) >= 2 {
			return m[1], true
		}
	}
	return "", false
}

// ScrapeURL 从详情页 URL 生成一条记录（链接抓取）。
// 用列表 id 字段的正则从 URL 里提取原生 id，再走详情解析。
func (s *RuleSource) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return model.Row{}, fmt.Errorf("链接不合法: %s", rawURL)
	}
	if s.pkg.Detail == nil && s.pkg.Resolve == nil {
		return model.Row{}, fmt.Errorf("源 %s 不支持链接抓取（没有 detail/resolve 段）", s.pkg.ID)
	}
	id, ok := extractIDFromURL(s.pkg.List.Fields, rawURL)
	if !ok {
		return model.Row{}, fmt.Errorf("这个链接不符合源 %s 的格式", s.pkg.ID)
	}
	if s.pkg.Resolve != nil && s.pkg.Resolve.matchesHost(u.Hostname()) {
		return s.scrapeViaResolve(ctx, u, id)
	}
	row, err := s.detailFor(ctx, id, rawURL)
	if err != nil {
		return model.Row{}, err
	}
	if row.PageURL == "" {
		row.PageURL = rawURL
	}
	return row, nil
}

// Cover 解析封面地址（缺省回落到详情页）。
func (s *RuleSource) Cover(ctx context.Context, r model.Row) (string, error) {
	if r.CoverURL != "" {
		return r.CoverURL, nil
	}
	if s.pkg.Detail == nil {
		return "", nil
	}
	d, err := s.detailFor(ctx, r.SourceID, r.PageURL)
	if err != nil {
		return "", err
	}
	return d.CoverURL, nil
}

func isDirectMediaURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "video.twimg.com" {
		return true
	}
	p := strings.ToLower(u.Path)
	for _, ext := range []string{".mp4", ".m3u8", ".mpd", ".webm", ".mov", ".mkv"} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

// ProbeMedia 供源诊断使用：确认解析出的地址实际返回音视频，而不只是非空。
func (s *RuleSource) ProbeMedia(ctx context.Context, rawURL string) (source.MediaProbe, error) {
	if s.http == nil {
		return source.MediaProbe{URL: rawURL}, fmt.Errorf("源 %s 没有 HTTP 探测能力", s.pkg.ID)
	}
	ct, head, err := s.http.ProbeMedia(ctx, rawURL)
	if err != nil {
		return source.MediaProbe{URL: rawURL, ContentType: ct}, err
	}
	return source.MediaProbe{
		URL:         rawURL,
		ContentType: ct,
		Media:       !source.LooksNonMedia(ct, head),
		Mode:        source.NormalizeMode(s.pkg.downloadKindFor(rawURL)),
	}, nil
}

// Resolve 解析可下载地址；签名地址过期由 RefreshOn410 交给下载器。
func (s *RuleSource) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	usable := func(raw string) bool {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return false
		}
		if s.http == nil {
			return isDirectMediaURL(raw)
		}
		ct, head, err := s.http.ProbeMedia(ctx, raw)
		if err != nil {
			// 探测失败不等于地址可用；只有明确的媒体扩展名才继续信任。
			return isDirectMediaURL(raw)
		}
		return !source.LooksNonMedia(ct, head)
	}

	if !usable(r.URL) {
		chosen := ""
		// 1. 站点的 X/Twitter 解析接口（只对配置的 OnlyHosts 生效）。
		if s.pkg.Resolve != nil {
			for _, candidate := range []string{strings.TrimSpace(r.URL), strings.TrimSpace(r.PageURL)} {
				u, err := url.Parse(candidate)
				if err != nil || !s.pkg.Resolve.matchesHost(u.Hostname()) {
					continue
				}
				rr, rerr := s.scrapeViaResolve(ctx, u, r.SourceID)
				if rerr != nil || strings.TrimSpace(rr.URL) == "" {
					continue
				}
				if !usable(rr.URL) {
					continue
				}
				chosen = rr.URL
				r.DownloadHeaders = rr.DownloadHeaders
				if strings.TrimSpace(rr.DownloadKind) != "" {
					r.DownloadKind = rr.DownloadKind
				}
				break
			}
		}
		// 2. 旧台账里的 URL 可能已过期；重新抓一次详情，使用新的 playable。
		if chosen == "" && s.pkg.Detail != nil && strings.TrimSpace(r.SourceID) != "" {
			if fresh, err := s.detailFor(ctx, r.SourceID, r.PageURL); err == nil && usable(fresh.URL) {
				chosen = fresh.URL
				r.DownloadHeaders = fresh.DownloadHeaders
				if strings.TrimSpace(fresh.DownloadKind) != "" {
					r.DownloadKind = fresh.DownloadKind
				}
			}
		}
		if chosen == "" {
			return source.DownloadSpec{}, fmt.Errorf("%w: 源 %s 条目 %s 的候选地址都不是音视频（可能是播放页/封面/广告）", ErrNoDirectMedia, s.pkg.ID, r.Token)
		}
		r.URL = chosen
	}

	spec := source.DownloadSpec{
		URL: r.URL, Mode: "http", Engine: source.EngineNative,
		PageURL: r.PageURL, Headers: map[string]string{},
	}
	if s.pkg.Auth != nil {
		spec.UseAuth = true
	}
	if s.pkg.Download == nil {
		return spec, nil
	}
	dl := s.pkg.Download
	spec.Quality = dl.Quality
	spec.Subtitles = append([]string{}, dl.SubtitleLangs...)
	// yt-dlp 引擎不依赖直链：把页面地址交给它重新解析（音视频合并、格式选择都在那边）。
	if strings.EqualFold(strings.TrimSpace(dl.Engine), "ytdlp") {
		page := strings.TrimSpace(r.PageURL)
		if page == "" {
			page = strings.TrimSpace(r.URL)
		}
		if page == "" {
			return spec, fmt.Errorf("源 %s 没有页面地址，无法交给 yt-dlp", s.pkg.ID)
		}
		if s.http != nil {
			if err := s.http.Allowed(page); err != nil {
				return spec, err
			}
		}
		spec.Engine = source.EngineYTDLP
		spec.Mode = source.ModeYTDLP
		spec.URL = page
		return spec, nil
	}
	vars := map[string]string{
		"baseUrl":  s.pkg.BaseURL,
		"id":       r.SourceID,
		"playable": r.URL,
		"pageUrl":  r.PageURL,
		"url":      r.URL,
		"token":    r.Token,
		"sourceId": r.SourceID,
	}
	target := dl.URL
	if target == "" {
		target = r.URL
	} else {
		target = subst(target, vars)
	}
	if target == "" {
		return spec, fmt.Errorf("源 %s 没有解析出下载地址", s.pkg.ID)
	}
	target = absoluteURL(s.pkg.BaseURL, target)
	if s.http != nil {
		if err := s.http.Allowed(target); err != nil {
			return spec, err
		}
	}
	headers := s.headers(dl.Headers)
	for k, v := range headers {
		headers[k] = subst(v, vars)
	}
	host := hostOf(target)
	for _, h := range dl.ExcludeHeaderHosts {
		if strings.EqualFold(h, host) {
			headers = map[string]string{}
			break
		}
	}
	spec.URL = target
	spec.Mode = source.NormalizeMode(s.pkg.downloadKindFor(target))
	spec.Headers = headers
	for code, rr := range dl.OnStatus {
		if (code == "403" || code == "410") && rr.Action == "refreshDetail" {
			spec.RefreshOn410 = true
		}
	}
	return spec, nil
}

// ---------- 小工具 ----------

func mergeRow(dst *model.Row, src model.Row) {
	if src.Title != "" {
		dst.Title = src.Title
	}
	if src.CoverURL != "" {
		dst.CoverURL = src.CoverURL
	}
	if src.URL != "" {
		dst.URL = src.URL
	}
	if src.DownloadKind != "" {
		dst.DownloadKind = src.DownloadKind
	}
	if src.DownloadHeaders != "" {
		dst.DownloadHeaders = src.DownloadHeaders
	}
	if src.PageURL != "" {
		dst.PageURL = src.PageURL
	}
	if src.Duration != "" {
		dst.Duration = src.Duration
		dst.Seconds = src.Seconds
	}
	if src.Res != "" {
		dst.Res = src.Res
	}
	if src.Views != "" {
		dst.Views = src.Views
	}
	if src.Likes != "" {
		dst.Likes = src.Likes
	}
	if src.Uploaded != "" {
		dst.Uploaded = src.Uploaded
	}
	if src.Extra != "" {
		dst.Extra = src.Extra
	}
}

func firstOf(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	return ""
}

func extraFields(m map[string]string) string {
	known := map[string]bool{
		"id": true, "sourceId": true, "title": true, "name": true,
		"cover": true, "coverUrl": true, "playable": true, "url": true, "playUrl": true,
		"pageUrl": true, "page_url": true, "page": true, "res": true, "views": true,
		"likes": true, "uploaded": true, "uploadDate": true, "duration": true,
	}
	extra := map[string]string{}
	for k, v := range m {
		if !known[k] && strings.TrimSpace(v) != "" {
			extra[k] = v
		}
	}
	if len(extra) == 0 {
		return ""
	}
	b, _ := json.Marshal(extra)
	return string(b)
}

func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func validNativeID(id string) bool {
	if id == "" || len(id) > 120 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}
