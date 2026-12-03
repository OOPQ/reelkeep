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
		if ytdlp.IsLegacyOpenLoad(err.Error()) {
			// 某些“榜单”实际只是单个播放页；List 走不通时再按单条解析试一次。
			if info, xerr := f.client.Extract(ctx, raw); xerr == nil {
				infos = []ytdlp.Info{info}
				err = nil
			}
		}
		if err != nil {
			return nil, err
		}
	}
	out := make([]model.RankEntry, 0, len(infos))
	for i, info := range infos {
		if entry, ok := rankEntryFromInfo(chart, info, i+1); ok {
			out = append(out, entry)
		}
	}
	if len(out) == 0 {
		// 有些“榜单”实际只是一个播放页；List 返回空时再按单条解析一次。
		if info, xerr := f.client.Extract(ctx, raw); xerr == nil {
			if entry, ok := rankEntryFromInfo(chart, info, 1); ok {
				out = append(out, entry)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("列表没有条目: %s", chart.ID)
	}
	return out, nil
}

func rankEntryFromInfo(chart model.RankChart, info ytdlp.Info, rank int) (model.RankEntry, bool) {
	native := strings.TrimSpace(info.ID)
	page := strings.TrimSpace(info.WebpageURL)
	if native == "" || page == "" {
		return model.RankEntry{}, false
	}
	provider := resolveEntryProvider(chart.Provider, info)
	cover := pickThumbnail(info, provider, native)
	extra, _ := json.Marshal(map[string]any{
		"duration": info.Duration, "thumbnail": cover, "thumbnails": info.Thumbnails,
		"uploader": info.Uploader, "views": info.ViewCount,
		"extractor": info.ExtractorKey,
	})
	return model.RankEntry{
		Rank: rank, Token: identity.Token(provider, native), UID: identity.UID(provider, native),
		Title: info.Title, PageURL: page, CoverURL: cover, Extra: string(extra),
	}, true
}

// resolveEntryProvider：自定义 yt-dlp 榜单通常 provider=ytdlp，只是引擎名，
// 不能当成内容平台。只有明确指定平台时才保留；否则从 extractor 推断。
func resolveEntryProvider(chartProvider string, info ytdlp.Info) string {
	p := identity.NormalizeProvider(chartProvider)
	if p == "" || p == "ytdlp" || p == "web" || p == "auto" {
		if inferred := identity.ProviderFromExtractor(info.ExtractorKey, info.Extractor); inferred != "" {
			p = inferred
		}
	}
	if p == "" {
		p = "web"
	}
	return p
}

func pickThumbnail(info ytdlp.Info, provider, native string) string {
	if u := strings.TrimSpace(info.Thumbnail); u != "" {
		return u
	}
	best, bestArea := "", 0
	for _, t := range info.Thumbnails {
		u := strings.TrimSpace(t.URL)
		if u == "" {
			continue
		}
		area := t.Width * t.Height
		if area >= bestArea {
			best, bestArea = u, area
		}
	}
	if best != "" {
		return best
	}
	if provider == "youtube" && native != "" {
		return "https://i.ytimg.com/vi/" + native + "/hqdefault.jpg"
	}
	return ""
}
