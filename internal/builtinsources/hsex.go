package builtinsources

import (
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

func hsex() *rule.Package {
	return &rule.Package{
		Schema:       1,
		ID:           "hsex",
		Name:         "Hsex",
		Version:      "1.0.3",
		Author:       "reelkeep",
		Description:  "hsex.icu 视频列表：最新/New、最热、周榜/Weekly、月榜/Monthly、5分钟/5min+、10分钟/+；播放地址为多码率 HLS，需要 ffmpeg；默认跟随系统代理。",
		BaseURL:      "https://hsex.icu",
		Hosts:        []string{"cdn.hdcdn.store", "i.hdcdn.store", "p.tengxuny.com"},
		Capabilities: standardCapabilities(),
		Defaults:     rule.Defaults{TimeoutSec: 25, Proxy: "system"},
		List: rule.List{
			URL:      "/list-{page}.htm",
			PageSize: 48,
			Ranks: []source.Rank{
				rankPath("latest", "最新 / New", "榜单", "/list-{page}.htm"),
				rankPath("hot", "最热", "榜单", "/list-{page}.htm?sort=hot"),
				rankPath("weekly", "周榜 / Weekly", "榜单", "/top7_list-{page}.htm"),
				rankPath("monthly", "月榜 / Monthly", "榜单", "/top_list-{page}.htm"),
				rankPath("min5", "5分钟 / 5min+", "时长", "/5min_list-{page}.htm"),
				rankPath("long", "10分钟 / +", "时长", "/long_list-{page}.htm"),
			},
			Item: "div.thumbnail",
			Fields: map[string]rule.Field{
				"cover":    field("div.image", attr("style"), regex("url\\('([^']+)'\\)")),
				"duration": field("var.duration"),
				"id":       field("a[href^='video-']", attr("href"), regex("video-(\\d+)\\.htm")),
				"title":    field("h5 a"),
			},
		},
		Detail: &rule.Detail{
			URL: "/video-{id}.htm",
			Fields: map[string]rule.Field{
				"cover":    rawRegex("poster=\"(https?://[^\"]+)\""),
				"duration": field("meta[property='video:duration']", attr("content")),
				"playable": field("source#video-source", attr("src")),
				"title":    field("meta[property='og:title']", attr("content")),
			},
		},
		Download: &rule.Download{
			Kind:    "hls",
			URL:     "{playable}",
			Headers: headers("Referer", "{baseUrl}/"),
			OnStatus: map[string]rule.RetryRule{
				"403": retry("refreshDetail"),
				"410": retry("refreshDetail"),
			},
		},
	}
}
