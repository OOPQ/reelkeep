package builtinsources

import (
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

func hanime1() *rule.Package {
	return &rule.Package{
		Schema:       1,
		ID:           "hanime1",
		Name:         "Hanime1",
		Version:      "1.0.2",
		Author:       "reelkeep",
		Description:  "Hanime1 静态 HTML 源，列表与详情直接提供 mp4 地址。",
		BaseURL:      "https://hanime1.me",
		Hosts:        []string{"vdownload.hembed.com", "vdownload-1.hembed.com", "vdownload-2.hembed.com", "vdownload-3.hembed.com", "vdownload-4.hembed.com", "vdownload-5.hembed.com", "vdownload-6.hembed.com", "vdownload-7.hembed.com", "vdownload-8.hembed.com", "vdownload-9.hembed.com", "vdownload-10.hembed.com", "hembed.com"},
		Capabilities: standardCapabilities(),
		Defaults:     rule.Defaults{TimeoutSec: 30},
		List: rule.List{
			URL:      "/search?page={page}",
			PageSize: 20,
			Ranks: []source.Rank{
				rankPath("latest", "最新上市", "榜单", "/search?sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%B8%82&page={page}"),
				rankPath("new", "最新上传", "榜单", "/search?sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
				rankPath("today", "本日排行", "榜单", "/search?sort=%E6%9C%AC%E6%97%A5%E6%8E%92%E8%A1%8C&page={page}"),
				rankPath("watching", "他们正在看", "榜单", "/search?sort=%E4%BB%96%E5%80%91%E5%9C%A8%E7%9C%8B&page={page}"),
				rankPath("week", "本周排行", "榜单", "/search?sort=%E6%9C%AC%E9%80%B1%E6%8E%92%E8%A1%8C&page={page}"),
				rankPath("month", "本月排行", "榜单", "/search?sort=%E6%9C%AC%E6%9C%88%E6%8E%92%E8%A1%8C&page={page}"),
				rankPath("rating", "最高评分", "榜单", "/search?sort=%E6%9C%80%E9%AB%98%E8%A9%95%E5%88%86&page={page}"),
				rankPath("favorite", "最多收藏", "榜单", "/search?sort=%E6%9C%80%E5%A4%9A%E6%94%B6%E8%97%8F&page={page}"),
				rankPath("views", "最多观看", "榜单", "/search?sort=%E6%9C%80%E5%A4%9A%E8%A7%80%E7%9C%8B&page={page}"),
				rankPath("release", "新作上市", "榜单", "/search?sort=%E6%96%B0%E4%BD%9C%E4%B8%8A%E5%B8%82&page={page}"),
				rankPath("genre-motion", "Motion Anime", "分类", "/search?genre=Motion%20Anime&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
				rankPath("genre-3dcg", "3DCG", "分类", "/search?genre=3DCG&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
				rankPath("genre-25d", "2.5D", "分类", "/search?genre=2.5D&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
				rankPath("genre-2d", "2D动画", "分类", "/search?genre=2D%E5%8B%95%E7%95%AB&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
				rankPath("genre-ai", "AI生成", "分类", "/search?genre=AI%E7%94%9F%E6%88%90&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
				rankPath("genre-mmd", "MMD", "分类", "/search?genre=MMD&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
				rankPath("genre-cosplay", "Cosplay", "分类", "/search?genre=Cosplay&sort=%E6%9C%80%E6%96%B0%E4%B8%8A%E5%82%B3&page={page}"),
			},
			Item: "a.video-link[href*=\"/watch?v=\"]",
			Fields: map[string]rule.Field{
				"cover":    field("img.main-thumb", attr("src"), absolute()),
				"duration": field(".duration", text()),
				"id":       field("a", attr("href"), regex("[?&]v=(\\d+)")),
				"pageUrl":  field("a", attr("href"), absolute()),
				"title":    field(".title", text()),
				"views":    field(".stats-container .stat-item:last-child", text(), regex("([0-9,]+)")),
			},
		},
		Playlist: &rule.Playlist{
			Item: "div.playlist-item-row",
			Name: field(".playlist-title", text()),
			Fields: map[string]rule.Field{
				"cover":    field("img.main-thumb", attr("src"), absolute()),
				"duration": field(".duration", text()),
				"id":       field("[data-href]", attr("data-href"), regex("[?&]v=(\\d+)")),
				"pageUrl":  field("[data-href]", attr("data-href"), absolute()),
				"title":    field(".video-title a", text()),
				"views":    field(".stats-container .stat-item:last-child", text(), regex("([0-9,]+)")),
			},
		},
		Detail: &rule.Detail{
			URL:    "/watch?v={id}",
			Always: true,
			Fields: map[string]rule.Field{
				"cover":    field("meta[property='og:image']", attr("content"), absolute()),
				"duration": field("meta[property='og:video:duration']", attr("content")),
				"playable": field("video source[size='1080']", attr("src"), absolute()),
				"title":    field("#shareBtn-title", text()),
				"views":    field("meta[property='og:description']", attr("content"), regex("([0-9,]+)")),
			},
		},
		Download: &rule.Download{
			Kind:    "http",
			URL:     "{playable}",
			Headers: headers("Referer", "{baseUrl}/"),
			OnStatus: map[string]rule.RetryRule{
				"410": retry("refreshDetail"),
			},
		},
	}
}
