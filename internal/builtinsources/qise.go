package builtinsources

import (
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

// qise 把同站的两个旧源（/videos 视频区、/video 单视频）合并成一个解析器：
//   - 列表卡片结构相同（div.video-elem），id/封面用 alternatives 同时兼容两种版式；
//   - 详情先试列表页给出的 view 页，再回退 /video/embed/{id} 取 m3u8；
//   - 下载方式 kind=auto：mp4 走 http，m3u8 走 hls。
//
// 旧 id qise-video 由 source.Registry.RegisterAlias 指到本解析器，旧台账/任务仍可刷新和下载。
func qise() *rule.Package {
	return &rule.Package{
		Schema:      1,
		ID:          "qise",
		Name:        "Qise / 91视频（视频区 + 单视频）",
		Version:     "1.1.0",
		Author:      "reelkeep",
		Description: "qise100：/videos 视频区与 /video 单视频合并。列表/详情兼容两种版式，mp4 直链走 HTTP、m3u8 走 HLS；登录 Cookie 用于高清/会员内容，并随媒体请求一起发送。",
		BaseURL:     "https://rfdjzz.qise100.com",
		Hosts: []string{
			"cdn.cdnkdjs.com",
			"cdn2.jiuse2.cloud",
			"cdn2.jiuse3.cloud",
			"cdn3.jiuse3.cloud",
			"cdn3.jiuse2.cloud",
			"int.qiniuyun56.xyz",
			"int.qiniuyun57.xyz",
			"int.ucloud165.xyz",
		},
		LinkMatch:    []string{"/videos/", "/video/"},
		Capabilities: standardCapabilities(),
		Defaults:     rule.Defaults{TimeoutSec: 30, Proxy: "system"},
		List: rule.List{
			URL:      "/videos/latest-updates/{page}",
			PageSize: 24,
			Ranks: append([]source.Rank{
				rankPath("latest-updates", "最近更新", "视频区", "/videos/latest-updates/{page}"),
				rankPath("top-rated", "最高评分", "视频区", "/videos/top-rated/{page}"),
				rankPath("most-popular", "最受欢迎", "视频区", "/videos/most-popular/{page}"),
				rankPath("europe-america", "欧美", "分类", "/videos/categories/europe-america/{page}"),
				rankPath("pixelated", "有码", "分类", "/videos/categories/pixelated/{page}"),
				rankPath("chinese", "国产", "分类", "/videos/categories/chinese/{page}"),
				rankPath("fornication", "乱伦", "分类", "/videos/categories/fornication/{page}"),
				rankPath("japan-korea", "日韩", "分类", "/videos/categories/japan-korea/{page}"),
				rankPath("anime", "动漫", "分类", "/videos/categories/anime/{page}"),
				rankPath("gangbang", "群交", "分类", "/videos/categories/gangbang/{page}"),
				rankPath("homosexual", "同性", "分类", "/videos/categories/homosexual/{page}"),
				rankPath("hd", "高清AV", "分类", "/videos/categories/hd/{page}"),
				rankPath("unpixelated", "无码", "分类", "/videos/categories/unpixelated/{page}"),
				rankPath("sm", "SM专区", "分类", "/videos/categories/sm/{page}"),
				rankPath("jijin", "片商集锦", "分类", "/videos/categories/jijin/{page}"),
				rankPath("guodong", "果冻传媒", "分类", "/videos/categories/guodong/{page}"),
				rankPath("xingkong", "星空传媒", "分类", "/videos/categories/xingkong/{page}"),
				rankPath("madou", "麻豆传媒", "分类", "/videos/categories/madou/{page}"),
				rankPath("tianmei", "天美传媒", "分类", "/videos/categories/tianmei/{page}"),
				rankPath("jingdong", "精东影业", "分类", "/videos/categories/jingdong/{page}"),
				rankPath("swag", "台湾SWAG", "分类", "/videos/categories/swag/{page}"),
				rankPath("tuzi", "兔子先生", "分类", "/videos/categories/tuzi/{page}"),
				rankPath("mitao", "蜜桃传媒", "分类", "/videos/categories/mitao/{page}"),
				rankPath("huangjia", "皇家华人", "分类", "/videos/categories/huangjia/{page}"),
			}, videoRanks()...),
			Item: "div.video-elem",
			Fields: map[string]rule.Field{
				"cover": {Alternatives: []rule.Field{
					field("div.img", attr("style"), regex("url\\('([^']+)'\\)"), absolute()),
					field("img.img", attr("src"), absolute()),
				}},
				"duration": field("small.layer"),
				// 视频区是 /videos/view/{id}/，单视频是 /video/view(?:hd)?/{id}，embed 链接也支持。
				"id": {Alternatives: []rule.Field{
					field("a[href^='/videos/view/']", attr("href"), regex("/videos/view/(\\d+)/")),
					field("a[href*='/video/view']", attr("href"), regex("/video/view(?:hd)?/([A-Za-z0-9]+)")),
					field("a[href*='/video/embed/']", attr("href"), regex("/video/embed/([A-Za-z0-9]+)")),
				}},
				"pageUrl": {Alternatives: []rule.Field{
					field("a.title", attr("href"), absolute()),
					field("a[href^='/videos/view/']", attr("href"), absolute()),
					field("a[href*='/video/view']", attr("href"), absolute()),
				}},
				"title": field("a.title"),
			},
		},
		Detail: &rule.Detail{
			// 先看列表给出的 view 页；单视频的 view 页通常只有播放器，再回退 embed 页。
			URLs:   []string{"{pageUrl}", "/video/embed/{id}"},
			Always: true,
			Fields: map[string]rule.Field{
				"cover": field("meta[property='og:image']", attr("content"), absolute()),
				"duration": {Alternatives: []rule.Field{
					field("meta[property='video:duration']", attr("content")),
					field("meta[property='og:video:duration']", attr("content")),
				}},
				"playable": {Alternatives: []rule.Field{
					rawRegex("data-src=\"(https?://[^\"]+\\.mp4[^\"]*)\""),
					rawRegex("(https?://[^\"']+\\.m3u8[^\"']*)"),
				}},
				"title": field("meta[property='og:title']", attr("content")),
			},
		},
		Download: &rule.Download{
			Kind:    "auto",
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

// videoRanks 是原 qise-video 的榜单；key 统一加 video- 前缀避免与视频区重名。
func videoRanks() []source.Rank {
	return []source.Rank{
		rankPath("video-all", "全部", "单视频", "/video?page={page}"),
		rankPath("video-hd", "高清视频", "单视频", "/video/category/hd?page={page}"),
		rankPath("video-hot-list", "当前最热", "单视频", "/video/category/hot-list?page={page}"),
		rankPath("video-latest", "最近更新", "单视频", "/video/category/latest?page={page}"),
		rankPath("video-longer-list", "20分钟以上", "时长", "/video/category/longer-list?page={page}"),
		rankPath("video-long-list", "10分钟以上", "时长", "/video/category/long-list?page={page}"),
		rankPath("video-month-discuss", "本月讨论", "榜单", "/video/category/month-discuss?page={page}"),
		rankPath("video-most-favorite", "收藏最多", "榜单", "/video/category/most-favorite?page={page}"),
		rankPath("video-nonpaid", "非付费", "单视频", "/video/category/nonpaid?page={page}"),
		rankPath("video-ori", "91原创", "单视频", "/video/category/ori?page={page}"),
		rankPath("video-recent-favorite", "最近加精", "榜单", "/video/category/recent-favorite?page={page}"),
		rankPath("video-recent-rating", "最近得分", "榜单", "/video/category/recent-rating?page={page}"),
		rankPath("video-top-favorite", "本月收藏", "榜单", "/video/category/top-favorite?page={page}"),
		rankPath("video-top-last", "上月最热", "榜单", "/video/category/top-last?page={page}"),
		rankPath("video-top-list", "本月最热", "榜单", "/video/category/top-list?page={page}"),
	}
}
