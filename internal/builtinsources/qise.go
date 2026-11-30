package builtinsources

import (
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

func qise() *rule.Package {
	return &rule.Package{
		Schema:       1,
		ID:           "qise",
		Name:         "Qise / 91视频",
		Version:      "1.0.1",
		Author:       "reelkeep",
		Description:  "qise100 视频区。/videos 分类列表 + 详情页 mp4；登录 Cookie 用于高清/会员内容，并随媒体请求一起发送。",
		BaseURL:      "https://rfdjzz.qise100.com",
		Hosts:        []string{"cdn.cdnkdjs.com", "cdn2.jiuse2.cloud", "cdn2.jiuse3.cloud", "cdn3.jiuse3.cloud", "cdn3.jiuse2.cloud", "int.qiniuyun56.xyz", "int.ucloud165.xyz"},
		LinkMatch:    []string{"/videos/"},
		Capabilities: standardCapabilities(),
		Defaults:     rule.Defaults{TimeoutSec: 30, Proxy: "system"},
		List: rule.List{
			URL:      "/videos/latest-updates/{page}",
			PageSize: 24,
			Ranks: []source.Rank{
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
			},
			Item: "div.video-elem",
			Fields: map[string]rule.Field{
				"cover":    field("div.img", attr("style"), regex("url\\('([^']+)'\\)")),
				"duration": field("small.layer"),
				"id":       field("a[href^='/videos/view/']", attr("href"), regex("/videos/view/(\\d+)/")),
				"pageUrl":  field("a[href^='/videos/view/']", attr("href"), absolute()),
				"title":    field("a.title"),
			},
		},
		Detail: &rule.Detail{
			URL: "{pageUrl}",
			Fields: map[string]rule.Field{
				"cover":    field("meta[property='og:image']", attr("content")),
				"playable": rawRegex("data-src=\"(https?://[^\"]+\\.mp4[^\"]*)\""),
				"title":    field("meta[property='og:title']", attr("content")),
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
		Auth: &rule.Auth{
			Type:     "cookie",
			LoginURL: "/login",
			Domains:  []string{"qise100.com"},
		},
	}
}
