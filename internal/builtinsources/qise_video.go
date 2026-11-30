package builtinsources

import (
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

func qiseVideo() *rule.Package {
	return &rule.Package{
		Schema:       1,
		ID:           "qise-video",
		Name:         "Qise 单视频 / 91",
		Version:      "1.0.1",
		Author:       "reelkeep",
		Description:  "qise100 /video 单视频分类（旧版）。列表卡片指向 viewhd，详情从 embed 页取 m3u8；登录 Cookie 可提高清晰度。",
		BaseURL:      "https://rfdjzz.qise100.com",
		Hosts:        []string{"cdn.cdnkdjs.com", "cdn2.jiuse2.cloud", "cdn2.jiuse3.cloud", "cdn3.jiuse3.cloud", "cdn3.jiuse2.cloud", "int.ucloud165.xyz"},
		LinkMatch:    []string{"/video/"},
		Capabilities: standardCapabilities(),
		Defaults:     rule.Defaults{TimeoutSec: 30, Proxy: "system"},
		List: rule.List{
			URL:      "/video?page={page}",
			PageSize: 24,
			Ranks: []source.Rank{
				rankPath("all", "全部", "单视频", "/video?page={page}"),
				rankPath("hd", "高清视频", "单视频", "/video/category/hd?page={page}"),
				rankPath("hot-list", "当前最热", "单视频", "/video/category/hot-list?page={page}"),
				rankPath("latest", "最近更新", "单视频", "/video/category/latest?page={page}"),
				rankPath("longer-list", "20分钟以上", "时长", "/video/category/longer-list?page={page}"),
				rankPath("long-list", "10分钟以上", "时长", "/video/category/long-list?page={page}"),
				rankPath("month-discuss", "本月讨论", "榜单", "/video/category/month-discuss?page={page}"),
				rankPath("most-favorite", "收藏最多", "榜单", "/video/category/most-favorite?page={page}"),
				rankPath("nonpaid", "非付费", "单视频", "/video/category/nonpaid?page={page}"),
				rankPath("ori", "91原创", "单视频", "/video/category/ori?page={page}"),
				rankPath("recent-favorite", "最近加精", "榜单", "/video/category/recent-favorite?page={page}"),
				rankPath("recent-rating", "最近得分", "榜单", "/video/category/recent-rating?page={page}"),
				rankPath("top-favorite", "本月收藏", "榜单", "/video/category/top-favorite?page={page}"),
				rankPath("top-last", "上月最热", "榜单", "/video/category/top-last?page={page}"),
				rankPath("top-list", "本月最热", "榜单", "/video/category/top-list?page={page}"),
			},
			Item: "div.video-elem",
			Fields: map[string]rule.Field{
				"cover":    field("img.img", attr("src"), absolute()),
				"duration": field("small.layer"),
				"id":       field("a[href*='/video/view']", attr("href"), regex("/video/view(?:hd)?/([A-Za-z0-9]+)")),
				"pageUrl":  field("a[href*='/video/view']", attr("href"), absolute()),
				"title":    field("a.title"),
			},
		},
		Detail: &rule.Detail{
			URL: "/video/embed/{id}",
			Fields: map[string]rule.Field{
				"cover":    field("meta[property='og:image']", attr("content")),
				"playable": rawRegex("https?://[^\"']+\\.m3u8[^\"']*"),
				"title":    field("meta[property='og:title']", attr("content")),
			},
		},
		Download: &rule.Download{
			Kind:    "hls",
			URL:     "{playable}",
			Headers: headers("Referer", "{baseUrl}/"),
			OnStatus: map[string]rule.RetryRule{
				"410": retry("refreshDetail"),
			},
		},
		Auth: &rule.Auth{
			Type:     "cookie",
			LoginURL: "/login",
			Domains:  []string{"qise100.com"},
		},
	}
}
