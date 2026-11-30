package rank

import (
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

// CatalogItem 是「可新增榜单」的目录项。目录是静态可枚举的，
// 用户不需要自己拼 URL；自定义 URL 仍作为兜底。
type CatalogItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Provider    string `json:"provider"`
	Engine      string `json:"engine"`
	Kind        string `json:"kind"`
	Period      string `json:"period,omitempty"`
	URL         string `json:"url"`
	SourceID    string `json:"sourceId,omitempty"`
	ChartKey    string `json:"chartKey,omitempty"`
	Description string `json:"description,omitempty"`
	Added       bool   `json:"added"`
}

type bilibiliCategory struct {
	RID  int
	Name string
}

// B 站常用分区。rid 来自公开 ranking/v2 接口；名称仅用于目录展示。
var bilibiliCategories = []bilibiliCategory{
	{1, "动画"}, {3, "音乐"}, {4, "游戏"}, {5, "娱乐"}, {11, "电视剧"},
	{13, "番剧"}, {17, "单机游戏"}, {23, "电影"}, {36, "科技"}, {119, "鬼畜"},
	{129, "舞蹈"}, {138, "搞笑"}, {155, "时尚"}, {160, "生活"}, {168, "国创"},
	{181, "影视"}, {188, "数码"}, {202, "资讯"}, {211, "美食"}, {217, "动物圈"},
	{223, "汽车"}, {234, "运动"},
}

// BilibiliCatalog 返回 B 站全站/原创 + 分区榜。
func BilibiliCatalog() []CatalogItem {
	out := []CatalogItem{
		{ID: "bilibili-all", Name: "B站全站榜", Provider: "bilibili", Engine: "bilibili", Kind: "numeric", Period: "all", URL: bilibiliRankURL, Description: "全站综合热度"},
		{ID: "bilibili-origin", Name: "B站原创榜", Provider: "bilibili", Engine: "bilibili", Kind: "numeric", Period: "origin", URL: "https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=origin", Description: "原创内容"},
	}
	for _, c := range bilibiliCategories {
		out = append(out, CatalogItem{
			ID: "bilibili-rid-" + strconv.Itoa(c.RID) + "-all", Name: "B站 · " + c.Name + "榜",
			Provider: "bilibili", Engine: "bilibili", Kind: "numeric", Period: "all",
			URL:         "https://api.bilibili.com/x/web-interface/ranking/v2?rid=" + strconv.Itoa(c.RID) + "&type=all",
			Description: "分区 " + strconv.Itoa(c.RID),
		})
	}
	return out
}

// CatalogFromListSource 把已配置的 yt-dlp 列表源变成目录项。
func CatalogFromListSource(key, name, provider, url string) CatalogItem {
	return CatalogItem{
		ID: "ytdlp-" + key, Name: name, Provider: provider, Engine: "ytdlp",
		Kind: "latest", URL: url, Description: "yt-dlp 列表",
	}
}

// CatalogFromSourceRank 把内置解析器里的单个 rank 变成目录项。
// 源榜单默认会在启动/导入时自动同步；这条目录项用于用户删除后手动恢复。
func CatalogFromSourceRank(key, name, provider string, rk source.Rank) CatalogItem {
	label := strings.TrimSpace(rk.Label)
	if label == "" {
		label = rk.Key
	}
	desc := "源榜单"
	if group := strings.TrimSpace(rk.Group); group != "" {
		desc += " · " + group
	}
	return CatalogItem{
		ID: "src-" + key + "-" + rk.Key, Name: name + " · " + label,
		Provider: provider, Engine: "rule", Kind: "latest",
		SourceID: key, ChartKey: rk.Key, Description: desc,
	}
}

// FilterCatalog 做不区分大小写的模糊匹配：优先子串，其次按顺序匹配字符。
func FilterCatalog(items []CatalogItem, q string) []CatalogItem {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return items
	}
	terms := strings.Fields(q)
	out := make([]CatalogItem, 0, len(items))
	for _, it := range items {
		hay := strings.ToLower(it.Name + " " + it.Provider + " " + it.ID + " " + it.Kind + " " + it.Period + " " + it.Description)
		ok := true
		for _, term := range terms {
			if !strings.Contains(hay, term) && !subsequence(hay, term) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Provider != out[j].Provider {
			return out[i].Provider < out[j].Provider
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// YouTubeChannelCatalog 把 yt-dlp 搜索结果里的频道去重成可添加的榜单。
func YouTubeChannelCatalog(infos []ytdlp.Info, limit int) []CatalogItem {
	seen := map[string]bool{}
	out := make([]CatalogItem, 0, len(infos))
	for _, info := range infos {
		channelURL := strings.TrimSpace(info.ChannelURL)
		if channelURL == "" {
			channelURL = strings.TrimSpace(info.UploaderURL)
		}
		if channelURL == "" {
			continue
		}
		channelURL = strings.TrimRight(channelURL, "/")
		if !strings.HasSuffix(channelURL, "/videos") {
			channelURL += "/videos"
		}
		sum := sha1.Sum([]byte(channelURL))
		id := "ytdlp-yt-" + hex.EncodeToString(sum[:6])
		if seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(info.Channel)
		if name == "" {
			name = strings.TrimSpace(info.Uploader)
		}
		if name == "" {
			name = "YouTube 频道"
		}
		out = append(out, CatalogItem{
			ID: id, Name: name + " · 最新", Provider: "youtube", Engine: "ytdlp",
			Kind: "latest", URL: channelURL, Description: "YouTube 频道 · 搜索",
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func subsequence(s, sub string) bool {
	sr, subr := []rune(s), []rune(sub)
	i := 0
	for _, r := range sr {
		if i < len(subr) && r == subr[i] {
			i++
		}
	}
	return i == len(subr)
}

// AsChart 把目录项转成榜单定义。
func AsChart(it CatalogItem) model.RankChart {
	c := model.RankChart{
		ID: it.ID, Name: it.Name, Provider: it.Provider, Engine: it.Engine,
		Kind: it.Kind, Period: it.Period, URLTemplate: it.URL,
		SourceID: it.SourceID, ChartKey: it.ChartKey,
		Enabled: true,
	}
	if c.SourceID != "" {
		c.Origin = "source"
	}
	return c
}
