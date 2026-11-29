package ytdlp

import (
	"net/url"
	"strings"
)

// KnownSites 是 yt-dlp 有专门解析器、我们不再自己抓取的热门站点。
// 命中这些站之后整条链接交给 yt-dlp（解析 + 下载），失败也不再回退网页解析，
// 避免通用解析把页面上的广告/预告当成正片。
var KnownSites = []string{
	// 综合视频
	"youtube.com", "youtu.be", "youtube-nocookie.com",
	"vimeo.com",
	"dailymotion.com", "dai.ly",
	"twitch.tv",
	"bilibili.com", "b23.tv",
	"nicovideo.jp", "nico.ms",
	"archive.org",
	"ted.com",
	// 社交
	"x.com", "twitter.com",
	"reddit.com", "redd.it",
	"tiktok.com",
	"instagram.com",
	"facebook.com", "fb.watch",
	"imgur.com",
	"9gag.com",
	"linkedin.com",
	// 音频 / 其他
	"soundcloud.com",
	"bandcamp.com",
	"rumble.com",
	"odysee.com",
	"bitchute.com",
	"streamable.com",
	"ok.ru",
	"vk.com",
}

// KnownSite 判断链接是否属于上面的热门站点，返回命中的域名。
func KnownSite(rawURL string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	for _, site := range KnownSites {
		if host == site || strings.HasSuffix(host, "."+site) {
			return site, true
		}
	}
	return "", false
}
