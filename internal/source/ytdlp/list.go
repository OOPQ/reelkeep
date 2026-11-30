package ytdlp

import (
	"context"
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/source"
	yt "github.com/OOPQ/reelkeep/internal/ytdlp"
)

// lister 抽成接口，便于测试注入。
type lister interface {
	Available() bool
	Version(ctx context.Context) (string, error)
	List(ctx context.Context, rawURL string, limit int) ([]yt.Info, error)
}

// ListAdapter 是 yt-dlp 的通用列表源：播放列表/频道/部分搜索页。
// 它只产出 ItemRef，详情/封面/下载仍由 Provider 引擎处理。
type ListAdapter struct {
	c        lister
	id       string
	name     string
	provider string
	url      string
	limit    int
}

// NewList 创建 yt-dlp 列表源。url 支持 {page} 占位符。
func NewList(c lister, id, name, url, provider string, limit int) *ListAdapter {
	if limit <= 0 {
		limit = 50
	}
	return &ListAdapter{c: c, id: id, name: name, url: url, provider: provider, limit: limit}
}

// ID 返回列表源 key。
func (l *ListAdapter) ID() string { return l.id }

// Provider 返回默认 provider；具体条目仍按 extractor 细化。
func (l *ListAdapter) Provider() string {
	if l.provider != "" {
		return identity.NormalizeProvider(l.provider)
	}
	return "ytdlp"
}

// Capabilities 返回能力。
func (l *ListAdapter) Capabilities() []string { return []string{"list", "ytdlp"} }

// HealthCheck 检查 yt-dlp 是否可用。
func (l *ListAdapter) HealthCheck(ctx context.Context) error {
	if l.c == nil || !l.c.Available() {
		return yt.ErrNotInstalled
	}
	_, err := l.c.Version(ctx)
	return err
}

// List 枚举列表并映射成 ItemRef。
func (l *ListAdapter) List(ctx context.Context, req source.ListRequest) ([]source.ItemRef, error) {
	if l.c == nil || !l.c.Available() {
		return nil, yt.ErrNotInstalled
	}
	limit := req.Limit
	if limit <= 0 {
		limit = l.limit
	}
	urls, pages := l.urls(req.Pages)
	var out []source.ItemRef
	for i, rawURL := range urls {
		infos, err := l.c.List(ctx, rawURL, limit)
		if err != nil {
			return nil, err
		}
		for _, info := range infos {
			native := strings.TrimSpace(info.ID)
			if native == "" {
				continue
			}
			provider := identity.ProviderFromExtractor(info.ExtractorKey, info.Extractor)
			if provider == "web" && l.provider != "" {
				provider = identity.NormalizeProvider(l.provider)
			}
			pageURL := strings.TrimSpace(info.WebpageURL)
			if pageURL == "" {
				pageURL = strings.TrimSpace(info.URL)
			}
			if pageURL == "" {
				pageURL = rawURL
			}
			page := 0
			if i < len(pages) {
				page = pages[i]
			}
			cover := strings.TrimSpace(info.Thumbnail)
			if cover == "" && len(info.Thumbnails) > 0 {
				cover = strings.TrimSpace(info.Thumbnails[0].URL)
			}
			out = append(out, source.ItemRef{
				Provider: provider, NativeID: native, PageURL: pageURL,
				TitleHint: strings.TrimSpace(info.Title), CoverURL: cover, Rank: req.Rank, Page: page,
			})
		}
	}
	return out, nil
}

func (l *ListAdapter) urls(pages []int) ([]string, []int) {
	if !strings.Contains(l.url, "{page}") {
		return []string{l.url}, []int{0}
	}
	if len(pages) == 0 {
		pages = []int{1}
	}
	out := make([]string, 0, len(pages))
	nums := make([]int, 0, len(pages))
	for _, p := range pages {
		out = append(out, strings.ReplaceAll(l.url, "{page}", strconv.Itoa(p)))
		nums = append(nums, p)
	}
	return out, nums
}
