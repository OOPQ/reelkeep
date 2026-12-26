// Package medialayout 是媒体文件命名与落点的唯一规则来源。
//
// 新布局是扁平的：<项目>/media/<source>@<展示名>.mp4。
// 展示名只影响文件名，不参与媒体身份判断；身份始终是 data.db 里的 items.uid。
// 旧布局 media/<source>/<file>.mp4、media/<engine>/<source>/<uid>.mp4 只用于扫描兼容和显式迁移。
package medialayout

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// WorkDirName 是媒体根下的隐藏工作区：下载中的 .part、分片状态与未发布成品都在这里，
// 不参与扫盘、占用统计与未登记文件提示。
const WorkDirName = ".work"

// maxFileNameRunes 控制最终文件名的长度，给 Windows 路径留出余量。
const maxFileNameRunes = 120

// Source 返回可安全作为文件名标签的来源名。
func Source(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), " ._-")
	if out == "" || isReserved(out) {
		out = "other"
	}
	if rs := []rune(out); len(rs) > 32 {
		out = string(rs[:32])
	}
	return out
}

// displayStem 把任意文件名/标题整理为不含扩展名的展示名。
func displayStem(display string) string {
	d := strings.TrimSpace(display)
	d = strings.ReplaceAll(d, "\\", "/")
	d = path.Base(d)
	if d == "." || d == "/" || d == ".." {
		d = ""
	}
	if ext := filepath.Ext(d); strings.EqualFold(ext, ".mp4") {
		d = strings.TrimSuffix(d, ext)
	}
	var b strings.Builder
	for _, r := range d {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			r = '_'
		}
		if r < 0x20 {
			continue
		}
		b.WriteRune(r)
	}
	d = strings.Trim(b.String(), " .")
	if d == "" {
		d = "video"
	}
	return d
}

func isReserved(name string) bool {
	base := strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name)))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

// Stem 返回不带扩展名的成品文件名（<source>@<展示名>）。
// 展示名已经带同一个 source@ 前缀时只保留一个 @；重复调用结果不变。
func Stem(source, display string) string {
	src := Source(source)
	d := displayStem(display)
	prefix := src + "@"
	for len(d) > len(prefix) && strings.EqualFold(d[:len(prefix)], prefix) {
		d = strings.TrimLeft(d[len(prefix):], " .")
	}
	if d == "" {
		d = "video"
	}
	if isReserved(d) {
		d = "_" + d
	}
	limit := maxFileNameRunes - len([]rune(src)) - 1 - len(".mp4")
	if limit < 8 {
		limit = 8
	}
	if rs := []rune(d); len(rs) > limit {
		d = strings.TrimRight(string(rs[:limit]), " .")
		if d == "" {
			d = "video"
		}
	}
	return src + "@" + d
}

// FileName 返回成品文件名：<source>@<展示名>.mp4。
func FileName(source, display string) string {
	return Stem(source, display) + ".mp4"
}

// Display 返回去掉路径、非法字符和 .mp4 扩展后的展示名（不含 source@ 前缀）。
func Display(source, display string) string {
	d := displayStem(display)
	prefix := Source(source) + "@"
	for len(d) > len(prefix) && strings.EqualFold(d[:len(prefix)], prefix) {
		d = strings.TrimLeft(d[len(prefix):], " .")
	}
	if d == "" {
		return "video"
	}
	return d
}

// UniqueStem 在展示名冲突时附加一个稳定后缀（优先取 UID 前 8 位）。
func UniqueStem(source, display, uid string) string {
	base := Stem(source, display)
	suffix := shortUID(uid)
	if suffix == "" {
		return base
	}
	return base + "~" + suffix
}

func shortUID(uid string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(uid)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
		if b.Len() >= 8 {
			break
		}
	}
	if s := b.String(); len(s) >= 4 {
		return s
	}
	sum := sha256.Sum256([]byte(uid))
	return hex.EncodeToString(sum[:4])
}

// WorkDir 返回媒体根下的隐藏工作区。
func WorkDir(content string) string {
	return filepath.Join(content, WorkDirName)
}

// WorkPath 返回某个条目的工作成品/临时文件路径（按稳定 UID 固定，不受标题变化影响）。
func WorkPath(content, uid string) (final, part string) {
	key := strings.TrimSpace(uid)
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		default:
			return '_'
		}
	}, key)
	if safe == "" || safe == "." || safe == ".." {
		safe = "video"
	}
	final = filepath.Join(WorkDir(content), safe+".mp4")
	return final, final + ".part"
}

// IsWorkPath 判断路径是否位于隐藏工作区。
func IsWorkPath(content, p string) bool {
	rel, err := filepath.Rel(WorkDir(content), p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ParseFlat 把一个扁平成品文件名拆成 (source, 展示主名)。
// ok=false 表示不带 source@ 标签，需要按内容/台账判断来源。
func ParseFlat(stem string) (source, display string, ok bool) {
	i := strings.Index(stem, "@")
	if i <= 0 || i == len(stem)-1 {
		return "", "", false
	}
	return Source(stem[:i]), stem[i+1:], true
}

// DescribeStem 用于日志/诊断。
func DescribeStem(source, display string) string {
	return fmt.Sprintf("%s@%s", Source(source), displayStem(display))
}
