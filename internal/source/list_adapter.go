package source

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
)

// ListSourceAdapter 把 v2 ListSource 接回现有 Scrape 管线：
// 列表源产出 ItemRef，逐条交给 Provider 详情器（通常是 source/ytdlp）。
type ListSourceAdapter struct {
	List   ListSource
	Detail URLScraper
}

// ID 返回源 key。
func (a *ListSourceAdapter) ID() string { return a.List.ID() }

// Capabilities 返回能力。
func (a *ListSourceAdapter) Capabilities() []string { return []string{"scrape", "list"} }

// HealthCheck 复用列表源检查。
func (a *ListSourceAdapter) HealthCheck(ctx context.Context) error { return a.List.HealthCheck(ctx) }

// Scrape 先取列表，再逐条补详情；单条失败不拖垮整轮，全部失败才报错。
func knownRefRow(ref ItemRef) model.Row {
	provider := identity.NormalizeProvider(ref.Provider)
	native := strings.TrimSpace(ref.NativeID)
	page := ""
	if ref.Page > 0 {
		page = strconv.Itoa(ref.Page)
	}
	return model.Row{
		Token: identity.Token(provider, native), Source: provider, SourceID: native,
		Site: identity.Label(provider), Title: ref.TitleHint, Rank: ref.Rank, Page: page,
		PageURL: ref.PageURL, URL: ref.PageURL, DownloadKind: "ytdlp",
	}
}

func (a *ListSourceAdapter) Scrape(ctx context.Context, req ScrapeRequest, emit func(model.Row) error) error {
	if a.List == nil {
		return fmt.Errorf("列表源未配置")
	}
	if a.Detail == nil {
		return fmt.Errorf("列表源缺少 Provider 详情器")
	}
	refs, err := a.List.List(ctx, ListRequest{
		Rank: req.Rank, Pages: req.Pages, Limit: req.Limit, Skip: req.Skip,
		PageSize: req.PageSize, Progress: req.Progress,
	})
	if err != nil {
		return err
	}
	if req.Progress != nil {
		req.Progress("details", 0, len(refs))
	}
	type result struct {
		row model.Row
		err error
	}
	skipDetail := make([]bool, len(refs))
	for i, ref := range refs {
		token := identity.Token(ref.Provider, ref.NativeID)
		if req.KnownTokens[token] || req.KnownTokens[strings.ToLower(token)] {
			skipDetail[i] = true
		}
	}
	results := make([]result, len(refs))
	workers := req.DetailWorkers
	if workers <= 0 {
		workers = 4
	}
	if workers > 16 {
		workers = 16
	}
	if workers > len(refs) {
		workers = len(refs)
	}
	if workers > 0 {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					if err := ctx.Err(); err != nil {
						results[i].err = err
						continue
					}
					if skipDetail[i] {
						results[i] = result{row: knownRefRow(refs[i])}
						continue
					}
					row, derr := a.Detail.ScrapeURL(ctx, refs[i].PageURL)
					results[i] = result{row: row, err: derr}
				}
			}()
		}
		for i := range refs {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	var firstErr error
	ok := 0
	for i, ref := range refs {
		res := results[i]
		if res.err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", ref.PageURL, res.err)
			}
			continue
		}
		row := res.row
		if strings.TrimSpace(row.Token) == "" {
			row.Token = identity.Token(ref.Provider, ref.NativeID)
			row.Source = identity.NormalizeProvider(ref.Provider)
			row.SourceID = strings.TrimSpace(ref.NativeID)
			row.Site = identity.Label(row.Source)
		}
		if ref.Rank != "" {
			row.Rank = ref.Rank
		}
		if ref.Page > 0 {
			row.Page = strconv.Itoa(ref.Page)
		}
		if strings.TrimSpace(row.Title) == "" {
			row.Title = ref.TitleHint
		}
		if err := emit(row); err != nil {
			return err
		}
		ok++
		if req.Progress != nil {
			req.Progress("details", i+1, len(refs))
		}
	}
	if ok == 0 && firstErr != nil {
		return firstErr
	}
	return nil
}
