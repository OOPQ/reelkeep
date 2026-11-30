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
		Version:      "1.0.2",
		Author:       "reelkeep",
		Description:  "Pektino 日榜/周榜/月榜/总榜。列表页 HTML 卡片 50 条/页；详情页读 schema.org VideoObject，直接给 mp4；video.twimg.com 不带第三方 Referer。",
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
				"playable": jsonLD("VideoObject.contentUrl"),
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
