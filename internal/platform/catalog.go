package platform

import (
	"sort"
	"strings"
)

type DefaultChart struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	Period string `json:"period,omitempty"`
}

type Platform struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Aliases       []string       `json:"aliases,omitempty"`
	Engine        string         `json:"engine"`
	Description   string         `json:"description,omitempty"`
	Auth          string         `json:"auth,omitempty"` // none | optional | required
	Capabilities  []string       `json:"capabilities,omitempty"`
	DefaultCharts []DefaultChart `json:"defaultCharts,omitempty"`
	Mode          string         `json:"mode"` // chart | link
	Featured      bool           `json:"featured,omitempty"`
}

type Info struct {
	Platform
	Installed  bool `json:"installed"`
	Configured bool `json:"configured"`
	ChartCount int  `json:"chartCount"`
}

func Catalog() []Platform {
	return []Platform{
		{
			ID: "youtube", Name: "YouTube", Aliases: []string{"油管", "yt", "youtube"},
			Engine: "ytdlp", Description: "频道/播放列表与单条视频", Auth: "optional",
			Capabilities: []string{"list", "detail", "download"}, Mode: "chart",
			DefaultCharts: []DefaultChart{{
				ID: "platform-youtube-official", Name: "YouTube 官方频道 · 最新",
				Kind: "latest", URL: "https://www.youtube.com/@YouTube/videos",
			}},
		},
		{
			ID: "bilibili", Name: "Bilibili", Aliases: []string{"B站", "哔哩哔哩", "b站"},
			Engine: "bilibili", Description: "全站/原创/分区排行榜", Auth: "optional",
			Capabilities: []string{"rank", "detail", "download"}, Mode: "chart",
			DefaultCharts: []DefaultChart{
				{ID: "bilibili-all", Name: "B站全站榜", Kind: "numeric", URL: "https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=all", Period: "all"},
				{ID: "bilibili-origin", Name: "B站原创榜", Kind: "numeric", URL: "https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=origin", Period: "origin"},
			},
		},
		{
			ID: "tiktok", Name: "TikTok", Aliases: []string{"抖音国际版", "tt", "tiktok"},
			Engine: "ytdlp", Description: "账号视频列表", Auth: "optional",
			Capabilities: []string{"list", "detail", "download"}, Mode: "chart",
			DefaultCharts: []DefaultChart{{
				ID: "platform-tiktok-official", Name: "TikTok 官方账号 · 最新",
				Kind: "latest", URL: "https://www.tiktok.com/@tiktok",
			}},
		},
		{
			ID: "vimeo", Name: "Vimeo", Aliases: []string{"vimeo"},
			Engine: "ytdlp", Description: "Staff Picks 与频道", Auth: "optional",
			Capabilities: []string{"list", "detail", "download"}, Mode: "chart",
			DefaultCharts: []DefaultChart{{
				ID: "platform-vimeo-staffpicks", Name: "Vimeo Staff Picks",
				Kind: "latest", URL: "https://vimeo.com/channels/staffpicks",
			}},
		},
		{
			ID: "twitch", Name: "Twitch", Aliases: []string{"图奇", "twitch"},
			Engine: "ytdlp", Description: "单条直播/视频链接；目录榜单暂不稳定", Auth: "optional",
			Capabilities: []string{"detail", "download"},
		},
		{
			ID: "x", Name: "X / Twitter", Aliases: []string{"twitter", "推特", "x"},
			Engine: "ytdlp", Description: "单条视频链接；需要登录 Cookie", Auth: "required",
			Capabilities: []string{"detail", "download"},
		},
		{
			ID: "instagram", Name: "Instagram", Aliases: []string{"ig", "图享", "instagram"},
			Engine: "ytdlp", Description: "单条 Reels/视频；需要登录 Cookie", Auth: "required",
			Capabilities: []string{"detail", "download"},
		},
		{
			ID: "facebook", Name: "Facebook", Aliases: []string{"fb", "脸书", "facebook"},
			Engine: "ytdlp", Description: "单条视频；多数内容需要登录 Cookie", Auth: "required",
			Capabilities: []string{"detail", "download"},
		},
		{
			ID: "dailymotion", Name: "Dailymotion", Aliases: []string{"dailymotion"},
			Engine: "ytdlp", Description: "单条视频/频道链接", Auth: "optional",
			Capabilities: []string{"detail", "download"},
		},
		{
			ID: "soundcloud", Name: "SoundCloud", Aliases: []string{"soundcloud", "sc"},
			Engine: "ytdlp", Description: "单条音轨/播放列表", Auth: "optional",
			Capabilities: []string{"detail", "download"},
		},
	}
}

func Find(id string) (Platform, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range Catalog() {
		if p.ID == id || hasAlias(p, id) {
			p.Featured = true
			return p, true
		}
	}
	return Platform{}, false
}

func FindIn(list []Platform, id string) (Platform, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range list {
		if p.ID == id || hasAlias(p, id) {
			return p, true
		}
	}
	return Platform{}, false
}

// Merge 把 yt-dlp 枚举出的站点和精选目录合并；精选平台排在最前。
func Merge(curated []Platform, extractors []string) []Platform {
	for i := range curated {
		curated[i].Featured = true
		if curated[i].Mode == "" {
			if len(curated[i].DefaultCharts) > 0 {
				curated[i].Mode = "chart"
			} else {
				curated[i].Mode = "link"
			}
		}
	}
	skip := map[string]bool{}
	for _, p := range curated {
		skip[p.ID] = true
		for _, a := range p.Aliases {
			skip[strings.ToLower(a)] = true
		}
	}
	seen := map[string]bool{}
	out := append([]Platform{}, curated...)
	for _, raw := range extractors {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if i := strings.IndexByte(raw, ':'); i > 0 {
			raw = raw[:i]
		}
		id := normalizeID(raw)
		switch id {
		case "", "generic", "html5", "file", "openalgo", "default":
			continue
		}
		if skip[id] || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, Platform{
			ID: id, Name: strings.TrimSpace(raw), Engine: "ytdlp", Mode: "link",
			Description: "yt-dlp 支持 · 单链接", Capabilities: []string{"detail", "download"},
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Featured != out[j].Featured {
			return out[i].Featured
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func normalizeID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		default:
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
				b.WriteByte('-')
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func Filter(q string) []Platform {
	return FilterList(Catalog(), q)
}

func FilterList(all []Platform, q string) []Platform {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return all
	}
	terms := strings.Fields(q)
	type scored struct {
		p     Platform
		score int
	}
	var out []scored
	for _, p := range all {
		id := strings.ToLower(p.ID)
		name := strings.ToLower(p.Name)
		aliases := strings.ToLower(strings.Join(p.Aliases, " "))
		desc := strings.ToLower(p.Description)
		total := 0
		ok := true
		for _, term := range terms {
			switch {
			case id == term || name == term || containsWord(aliases, term):
				total += 100
			case strings.Contains(name, term) || strings.Contains(aliases, term) || strings.Contains(id, term):
				total += 50
			case strings.Contains(desc, term):
				total += 5
			case len(term) >= 3 && len(name+" "+aliases+" "+id) <= len(term)*3 && subsequence(name+" "+aliases+" "+id, term):
				total += 1
			default:
				ok = false
			}
			if !ok {
				break
			}
		}
		if ok {
			out = append(out, scored{p, total})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].p.Featured != out[j].p.Featured {
			return out[i].p.Featured
		}
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].p.Name < out[j].p.Name
	})
	res := make([]Platform, len(out))
	for i := range out {
		res[i] = out[i].p
	}
	return res
}

func containsWord(s, word string) bool {
	for _, f := range strings.Fields(s) {
		if f == word {
			return true
		}
	}
	return false
}

func hasAlias(p Platform, id string) bool {
	for _, a := range p.Aliases {
		if strings.EqualFold(a, id) {
			return true
		}
	}
	return false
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
