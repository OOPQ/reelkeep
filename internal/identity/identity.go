// Package identity 定义 Reelkeep 的稳定条目身份：provider + nativeID + token + uid。
//
// 设计约束：
//   - provider 统一小写，作为 source 字段；
//   - nativeID 保留大小写（YouTube 等站点区分大小写），只做 URL 转义；
//   - token = provider@nativeID，用于对外展示和 API；
//   - uid = hash(provider, nativeID)，用于媒体文件/合集/标签等稳定关联，
//     token 迁移时不能跟着变。
package identity

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

var providerRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Extractors 把 yt-dlp 的 extractor_key / extractor 映射成稳定的 provider slug。
var Extractors = map[string]string{
	"youtube":          "youtube",
	"youtubetab":       "youtube",
	"youtube:tab":      "youtube",
	"youtubeplaylist":  "youtube",
	"youtubesearch":    "youtube",
	"bilibili":         "bilibili",
	"bilibilidangumi":  "bilibili",
	"bilibili:bangumi": "bilibili",
	"twitter":          "x",
	"x":                "x",
	"tiktok":           "tiktok",
	"instagram":        "instagram",
	"reddit":           "reddit",
	"vimeo":            "vimeo",
	"dailymotion":      "dailymotion",
	"twitch":           "twitch",
	"twitchvod":        "twitch",
	"nicovideo":        "niconico",
	"niconico":         "niconico",
	"soundcloud":       "soundcloud",
	"facebook":         "facebook",
	"vk":               "vk",
	"ok":               "ok",
	"rumble":           "rumble",
	"odysee":           "odysee",
	"bitchute":         "bitchute",
	"streamable":       "streamable",
	"archiveorg":       "archive",
	"archive":          "archive",
	"generic":          "web",
}

// Labels 是 provider 的展示名；没有配置时回退到首字母大写。
var Labels = map[string]string{
	"youtube":     "YouTube",
	"bilibili":    "Bilibili",
	"x":           "X",
	"tiktok":      "TikTok",
	"instagram":   "Instagram",
	"reddit":      "Reddit",
	"vimeo":       "Vimeo",
	"dailymotion": "Dailymotion",
	"twitch":      "Twitch",
	"niconico":    "Niconico",
	"soundcloud":  "SoundCloud",
	"facebook":    "Facebook",
	"vk":          "VK",
	"ok":          "OK.ru",
	"rumble":      "Rumble",
	"odysee":      "Odysee",
	"bitchute":    "BitChute",
	"streamable":  "Streamable",
	"archive":     "Archive.org",
	"web":         "网页",
	"local":       "本地",
	"other":       "其他",
	"torrent":     "磁力",
	"magnet":      "磁力",
}

// NormalizeProvider 把任意字符串规整成合法 provider slug。
func NormalizeProvider(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	var b strings.Builder
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		case r == '-' || r == ' ' || r == '.' || r == ':':
			b.WriteByte('-')
		}
		if b.Len() >= 32 {
			break
		}
	}
	out := strings.Trim(b.String(), "-_")
	if out == "" {
		return "web"
	}
	if providerRe.MatchString(out) {
		return out
	}
	return "web"
}

// ProviderFromExtractor 优先用 yt-dlp 的 extractor_key / extractor 推导 provider。
func ProviderFromExtractor(extractorKey, extractor string) string {
	for _, raw := range []string{extractorKey, extractor} {
		key := normalizeKey(raw)
		if key == "" {
			continue
		}
		if p, ok := Extractors[key]; ok {
			return p
		}
	}
	for _, raw := range []string{extractorKey, extractor} {
		if p := NormalizeProvider(raw); p != "web" {
			return p
		}
	}
	return "web"
}

// ProviderFromValues 在 legacy 迁移时按优先级推导 provider。
// 依次看 extractorKey、extractor、site、source；都推不出来时用 web。
func ProviderFromValues(values ...string) string {
	if len(values) >= 2 {
		if p := ProviderFromExtractor(values[0], values[1]); p != "web" {
			return p
		}
	}
	for _, v := range values {
		if p := NormalizeProvider(v); p != "web" {
			return p
		}
	}
	return "web"
}

// Label 返回 provider 的展示名。
func Label(provider string) string {
	provider = NormalizeProvider(provider)
	if v, ok := Labels[provider]; ok {
		return v
	}
	parts := strings.Split(provider, "-")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// Token 生成规范 token。nativeID 为空时由调用方决定回退（通常用 URL hash）。
func Token(provider, nativeID string) string {
	p := NormalizeProvider(provider)
	id := strings.TrimSpace(nativeID)
	if id == "" {
		return p
	}
	return p + "@" + url.PathEscape(id)
}

// ParseToken 解析 provider@nativeID。没有 @ 时 ok=false（交给 legacy alias）。
func ParseToken(raw string) (provider, nativeID string, ok bool) {
	raw = strings.TrimSpace(raw)
	i := strings.IndexByte(raw, '@')
	if i <= 0 || i >= len(raw)-1 {
		return "", "", false
	}
	provider = NormalizeProvider(raw[:i])
	nativeID, err := url.PathUnescape(raw[i+1:])
	if err != nil || strings.TrimSpace(nativeID) == "" {
		return "", "", false
	}
	return provider, nativeID, true
}

// IsCanonical 判断 token 是否已经是 provider@nativeID。
func IsCanonical(raw string) bool {
	_, _, ok := ParseToken(raw)
	return ok
}

// UID 计算稳定媒体身份。与 model.MediaUID 使用同一算法，保证迁移前后一致。
func UID(provider, nativeID string) string {
	return model.MediaUID(NormalizeProvider(provider), strings.TrimSpace(nativeID), "")
}

// IsProvider 判断 slug 是否是已知 provider（用于旧数据回填 engine）。
func IsProvider(slug string) bool {
	slug = NormalizeProvider(slug)
	if _, ok := Labels[slug]; ok {
		return true
	}
	for _, p := range Extractors {
		if p == slug {
			return true
		}
	}
	return false
}

// EngineFor 推断条目由谁产生：ytdlp / rule / web / local / torrent。
// 新行应显式写 engine；这里用于旧库回填和缺省兜底。
func EngineFor(source, extra string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	if extraHasExtractor(extra) {
		return "ytdlp"
	}
	switch source {
	case "ytdlp":
		return "ytdlp"
	case "web", "other", "":
		return "web"
	case "local":
		return "local"
	case "torrent", "magnet":
		return "torrent"
	}
	if IsProvider(source) {
		return "ytdlp"
	}
	return "rule"
}

// OriginFor 推断来源类别：provider / imported / builtin / legacy。
func OriginFor(engine string) string {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "ytdlp":
		return "provider"
	case "rule":
		return "imported"
	case "web", "local", "torrent":
		return "builtin"
	default:
		return "legacy"
	}
}

func extraHasExtractor(extra string) bool {
	if strings.TrimSpace(extra) == "" {
		return false
	}
	var m map[string]any
	if json.Unmarshal([]byte(extra), &m) != nil {
		return false
	}
	for _, k := range []string{"extractor", "extractorKey"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

func normalizeKey(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	var b strings.Builder
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}
