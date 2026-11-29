package source

import (
	"context"
	"fmt"
	"strconv"
	"strings"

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
	var firstErr error
	ok := 0
	for i, ref := range refs {
		if err := ctx.Err(); err != nil {
			return err
		}
		row, derr := a.Detail.ScrapeURL(ctx, ref.PageURL)
		if derr != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", ref.PageURL, derr)
			}
			continue
		}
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
