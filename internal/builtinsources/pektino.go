package builtinsources

import (
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

func pektino() *rule.Package {
	return &rule.Package{
		Schema:       1,
		ID:           "pektino",
		Name:         "Pektino",
		Version:      "1.1.0",
		Author:       "reelkeep",
		Description:  "Pektino 日榜/周榜/月榜/总榜。列表页 HTML 卡片 50 条/页；详情页优先提取 schema.org VideoObject 和页面内 video.twimg.com mp4；video.twimg.com 不带第三方 Referer。",
		BaseURL:      "https://pektino.com",
		Hosts:        []string{"video.twimg.com", "pbs.twimg.com"},
		LinkHosts:    []string{"x.com", "twitter.com"},
		Capabilities: standardCapabilities(),
		Defaults:     rule.Defaults{TimeoutSec: 30, MaxBytes: 8388608},
		List: rule.List{
			URL:      "/zh-CN/{rank}?page={page}",
			PageSize: 50,
			Ranks: []source.Rank{
				rankPath("daily", "日榜", "", "/zh-CN?page={page}"),
				rank("weekly", "周榜"),
				rank("monthly", "月榜"),
				rank("all", "总榜"),
			},
			Item: "a[href^='/zh-CN/movie/']",
			Fields: map[string]rule.Field{
				"cover":    field("img", attr("src"), absolute()),
				"duration": field("div.absolute.bottom-2.right-2", text()),
				"id":       field("a", attr("href"), regex("(?:/movie/|status/)([A-Za-z0-9_-]+)")),
				"pageUrl":  field("a", attr("href"), absolute()),
			},
		},
		Detail: &rule.Detail{
			URL:    "/zh-CN/movie/{id}",
			Always: true,
			Fields: map[string]rule.Field{
				"cover":    jsonLD("VideoObject.thumbnailUrl"),
				"duration": jsonLD("VideoObject.duration"),
				"playable": {Alternatives: []rule.Field{
					// 页面可能在脚本/JSON-LD 中直接给 video.twimg.com 的 mp4；优先它，
					// 避免 contentUrl 被改成播放页或图片后误当成下载地址。
					rawRegex(`https://video\.twimg\.com/[^"'\s<>\\]+\.mp4[^"'\s<>\\]*`),
					jsonLD("VideoObject.contentUrl"),
					field("video[src]", attr("src"), absolute()),
					field("source[src]", attr("src"), absolute()),
					field("meta[property='og:video']", attr("content"), absolute()),
					field("meta[name='twitter:player:stream']", attr("content"), absolute()),
				}},
				"title":    jsonLD("VideoObject.name"),
				"uploaded": jsonLD("VideoObject.uploadDate"),
				"views":    jsonLD("VideoObject.interactionStatistic[0].userInteractionCount"),
			},
		},
		Resolve: &rule.Resolve{
			URL:       "https://pektino.com/api/media",
			Method:    "POST",
			Body:      "{\"url\":\"{pageUrl}\",\"status\":\"draft\",\"saved_from_lang\":\"zh-CN\"}",
			Headers:   headers("Content-Type", "application/json", "Referer", "https://pektino.com/zh-CN"),
			OnlyHosts: []string{"x.com", "twitter.com"},
			Fields: map[string]rule.Field{
				"cover":    jsonPath("$.data.thumbnail"),
				"playable": jsonPath("$.data.url"),
				"title":    jsonPath("$.data.url_cd"),
			},
		},
		Download: &rule.Download{
			Kind:               "http",
			URL:                "{playable}",
			Headers:            headers("Referer", "{pageUrl}"),
			ExcludeHeaderHosts: []string{"video.twimg.com"},
		},
	}
}
