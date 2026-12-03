package ytdlp

import "strings"

// 画质上限枚举；与 source.ValidQuality 保持一致。
const (
	QualityBest = "best"
	Quality2160 = "2160"
	Quality1440 = "1440"
	Quality1080 = "1080"
	Quality720  = "720"
	Quality480  = "480"
)

// FormatSelector 把画质上限翻译成 yt-dlp 的 -f 格式串。
// 用 height 过滤而不是只排序，避免选了 720 却下来 4K。
func FormatSelector(quality string) string {
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case Quality2160:
		return "bv*[height<=2160]+ba/b[height<=2160]/b"
	case Quality1440:
		return "bv*[height<=1440]+ba/b[height<=1440]/b"
	case Quality1080:
		return "bv*[height<=1080]+ba/b[height<=1080]/b"
	case Quality720:
		return "bv*[height<=720]+ba/b[height<=720]/b"
	case Quality480:
		return "bv*[height<=480]+ba/b[height<=480]/b"
	default:
		return "bv*+ba/b"
	}
}

// SubtitleLangs 把设置里的逗号/分号/空格分隔语言列表归一化并去重。
func SubtitleLangs(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	})
	out := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, f := range fields {
		f = strings.ToLower(strings.TrimSpace(f))
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
		if len(out) >= 8 {
			break
		}
	}
	return out
}
