package rank

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

type YtDlpFetcher struct {
	client *ytdlp.Client
}

func NewYtDlpFetcher(client *ytdlp.Client) *YtDlpFetcher {
	return &YtDlpFetcher{client: client}
}

func (f *YtDlpFetcher) Fetch(ctx context.Context, chart model.RankChart, req Request) ([]model.RankEntry, error) {
	if f.client == nil || !f.client.Available() {
		return nil, ytdlp.ErrNotInstalled
	}
	raw := strings.TrimSpace(chart.URLTemplate)
	if raw == "" {
		return nil, fmt.Errorf("榜单未配置 URL: %s", chart.ID)
	}
	raw = strings.ReplaceAll(raw, "{page}", "1")
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	infos, err := f.client.List(ctx, raw, limit)
	if err != nil {
		return nil, err
	}
	out := make([]model.RankEntry, 0, len(infos))
	for i, info := range infos {
		native := strings.TrimSpace(info.ID)
		page := strings.TrimSpace(info.WebpageURL)
		if native == "" || page == "" {
			continue
		}
		provider := strings.TrimSpace(chart.Provider)
		if provider == "" {
			provider = identity.ProviderFromExtractor(info.ExtractorKey, info.Extractor)
		}
		if provider == "" {
			provider = "web"
		}
		provider = identity.NormalizeProvider(provider)
		extra, _ := json.Marshal(map[string]any{
			"duration": info.Duration, "thumbnail": info.Thumbnail,
			"uploader": info.Uploader, "views": info.ViewCount,
		})
		out = append(out, model.RankEntry{
			Rank: i + 1, Token: identity.Token(provider, native), UID: identity.UID(provider, native),
			Title: info.Title, PageURL: page, CoverURL: strings.TrimSpace(info.Thumbnail), Extra: string(extra),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("列表没有条目: %s", chart.ID)
	}
	return out, nil
}
