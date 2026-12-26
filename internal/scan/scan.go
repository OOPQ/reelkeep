// Package scan 负责「媒体目录 → 台账」的扫盘回填。
//
// 语义与旧版（PowerShell）逐条对齐：
//   - 递归 4 层查找 *.mp4，文件名去掉 Windows 的 " (1)" 重名后缀
//   - token 与文件名（不含扩展名、小写）匹配
//   - 有文件：回填 file_* 并把状态标成 done（回收站除外）
//   - 文件消失：清空 file_*；原本是「自动标 done」的回退成 new
//   - 目录不可达：什么都不改（移动硬盘没挂载时不能把 done 全打回 new）
package scan

import (
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
)

var dupSuffix = regexp.MustCompile(`\s*\(\d+\)\s*$`)

// Entry 是媒体目录里的一个视频文件。
type Entry struct {
	Token      string `json:"token"`
	File       string `json:"file"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Date       string `json:"date"`
	SourceHint string `json:"sourceHint,omitempty"`
}

// Partial 是未完成的下载（.part / .xltd）。
type Partial struct {
	Name string
	Size int64
}

// Index 是一次扫盘的结果。
type Index struct {
	Dir     string
	Exists  bool
	Files   map[string]Entry // key: 小写 token
	Paths   map[string]Entry // key: 规范化绝对路径，用于修复已有 file_path 但文件名不再匹配 token 的旧行
	Partial []Partial
}

func pathKey(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// Build 扫描目录（PS 的 Get-DownloadIndex 等价物）。
func Build(dir string) Index {
	idx := Index{Dir: dir, Files: map[string]Entry{}, Paths: map[string]Entry{}}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return idx
	}
	idx.Exists = true

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 权限/瞬间消失的文件跳过，不让整次扫描失败
		}
		if d.IsDir() {
			if rel, e := filepath.Rel(dir, path); e == nil && rel != "." {
				// 隐藏目录（.work 下载工作区等）不放成品，不参与扫描。
				if strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				// PS -Depth 4：目录层级超过 4 不再深入
				if strings.Count(rel, string(os.PathSeparator)) >= 4 {
					return filepath.SkipDir
				}
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".mp4" && ext != ".part" && ext != ".xltd" {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return nil
		}
		if ext != ".mp4" {
			idx.Partial = append(idx.Partial, Partial{Name: d.Name(), Size: info.Size()})
			return nil
		}
		stem := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		plain := dupSuffix.ReplaceAllString(stem, "")
		if plain == "" {
			return nil
		}
		hint := ""
		if rel, e := filepath.Rel(dir, path); e == nil {
			parts := strings.Split(rel, string(os.PathSeparator))
			if len(parts) > 1 {
				hint = strings.ToLower(parts[0]) // media/<source>/...，用目录名辅助识别来源
			} else if src, _, ok := medialayout.ParseFlat(plain); ok {
				hint = src // 扁平布局的 source@ 标签只作为消歧提示
			}
		}
		key := strings.ToLower(plain)
		entry := Entry{
			Token:      plain,
			File:       path,
			Name:       d.Name(),
			Size:       info.Size(),
			Date:       info.ModTime().Format("2006-01-02 15:04:05"),
			SourceHint: hint,
		}
		idx.Paths[pathKey(path)] = entry
		if prev, ok := idx.Files[key]; ok {
			// 同时存在 "a.mp4" 和 "a (1).mp4" 时优先正名，别让副本抢走条目
			if dupSuffix.MatchString(strings.TrimSuffix(prev.Name, filepath.Ext(prev.Name))) && stem == plain {
				idx.Files[key] = entry
			}
			return nil
		}
		idx.Files[key] = entry
		return nil
	})
	return idx
}

// AddFile 把刚完成的下载文件补进当前索引，避免必须先手动扫盘才能刷新容量统计。
func (idx *Index) AddFile(p string) (Entry, bool) {
	p = strings.TrimSpace(p)
	if p == "" || !strings.EqualFold(filepath.Ext(p), ".mp4") {
		return Entry{}, false
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return Entry{}, false
	}
	stem := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	plain := dupSuffix.ReplaceAllString(stem, "")
	if plain == "" {
		return Entry{}, false
	}
	if idx.Files == nil {
		idx.Files = map[string]Entry{}
	}
	if idx.Paths == nil {
		idx.Paths = map[string]Entry{}
	}
	entry := Entry{
		Token: plain, File: p, Name: filepath.Base(p), Size: st.Size(),
		Date: st.ModTime().Format("2006-01-02 15:04:05"),
	}
	idx.Paths[pathKey(p)] = entry
	key := strings.ToLower(plain)
	if _, exists := idx.Files[key]; !exists {
		idx.Files[key] = entry
	}
	return entry, true
}

// OrphansFromIndex 返回媒体目录里没有任何行 FilePath 指向的 mp4。
// 孤儿判断必须按完整路径，不能只看 token/UID 文件名，否则 source_id 命名的文件会误报。
func OrphansFromIndex(idx Index, rows []model.Row) []Entry {
	known := make(map[string]bool, len(rows))
	for i := range rows {
		if p := strings.TrimSpace(rows[i].FilePath); p != "" {
			known[pathKey(p)] = true
		}
	}
	out := make([]Entry, 0)
	for _, e := range idx.Paths {
		if !known[pathKey(e.File)] {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

func Orphans(dir string, rows []model.Row) []Entry {
	return OrphansFromIndex(Build(dir), rows)
}

// SourceKeys 返回一个台账行可能对应的文件名（小写，不含扩展名）：
// token、稳定 MediaUID、source_id、直链文件名。扫盘和导入共用，避免生成重复行。
func SourceKeys(r model.Row) []string {
	var out []string
	add := func(v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			return
		}
		for _, x := range out {
			if x == v {
				return
			}
		}
		out = append(out, v)
	}
	add(r.Token)
	add(model.MediaUID(r.Source, r.SourceID, r.Token))
	add(r.SourceID)
	add(urlStem(r.URL))
	uid := model.MediaUID(r.Source, r.SourceID, r.Token)
	add(medialayout.Stem(r.Source, uid))
	add(medialayout.Stem(r.Source, r.Token))
	return out
}

func urlStem(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	base := path.Base(u.Path)
	if base == "" || base == "." || base == "/" {
		return ""
	}
	stem := strings.ToLower(strings.TrimSuffix(base, path.Ext(base)))
	// 这些是 HLS/DASH/播放器常见的占位文件名，不能用来匹配台账。
	switch stem {
	case "index", "play", "video", "master", "media", "file", "download", "manifest":
		return ""
	}
	return stem
}

// Apply 把扫盘结果套到台账上，返回需要落库的脏行、命中数、孤立文件。
func (idx Index) Apply(rows []model.Row, keepStatus bool) (dirty []model.Row, found int, orphans []Entry) {
	if !idx.Exists {
		return nil, 0, nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	ledger := make(map[string]bool, len(rows)*4)
	sidCount := make(map[string]int, len(rows))
	urlCount := make(map[string]int, len(rows))
	for i := range rows {
		r := &rows[i]
		for _, k := range SourceKeys(*r) {
			ledger[k] = true
		}
		if sid := strings.ToLower(strings.TrimSpace(r.SourceID)); sid != "" {
			sidCount[sid]++
		}
		if uk := urlStem(r.URL); uk != "" {
			urlCount[uk]++
		}
	}

	used := make(map[string]bool, len(idx.Files))
	for i := range rows {
		r := &rows[i]
		tokenKey := strings.ToLower(r.Token)
		uidKey := strings.ToLower(model.MediaUID(r.Source, r.SourceID, r.Token))
		var f Entry
		var ok bool
		// 已有 file_path 的行优先按路径直接命中：即使文件名是迅雷/自定义名称，
		// 或 token 改过，也能回填/刷新文件大小，避免把有效文件误清空。
		if r.FilePath != "" {
			if e, exists := idx.Paths[pathKey(r.FilePath)]; exists {
				f, ok = e, true
			}
		}
		if !ok {
			candidates := []string{
				uidKey, tokenKey,
				strings.ToLower(medialayout.Stem(r.Source, uidKey)),
				strings.ToLower(medialayout.Stem(r.Source, tokenKey)),
			}
			if sid := strings.TrimSpace(r.SourceID); sid != "" {
				candidates = append(candidates, strings.ToLower(medialayout.Stem(r.Source, sid)))
			}
			for _, k := range candidates {
				if k == "" {
					continue
				}
				if e, exists := idx.Files[k]; exists {
					f, ok = e, true
					break
				}
			}
		}
		// 迅雷等外部工具常把文件存成 source_id 或链接文件名，不带 source@ 前缀。
		if !ok {
			if sid := strings.ToLower(strings.TrimSpace(r.SourceID)); sid != "" {
				if e, exists := idx.Files[sid]; exists {
					if sidCount[sid] <= 1 || (e.SourceHint != "" && e.SourceHint == strings.ToLower(r.Source)) {
						f, ok = e, true
					}
				}
			}
		}
		if !ok {
			if uk := urlStem(r.URL); uk != "" {
				if e, exists := idx.Files[uk]; exists {
					if urlCount[uk] <= 1 || (e.SourceHint != "" && e.SourceHint == strings.ToLower(r.Source)) {
						f, ok = e, true
					}
				}
			}
		}
		if ok && used[f.File] {
			continue // 同一文件已绑定给更明确的条目，不重复占用
		}
		if !ok {
			if r.FileName != "" || r.FilePath != "" {
				r.FileName, r.FilePath, r.FileSize, r.FileDate = "", "", "", ""
				r.FileAddedAt = ""
				dirty = append(dirty, *r)
			}
			if !keepStatus && r.Status == "done" && (r.Note == "auto:file" || r.Note == "scan:init") {
				r.Status = "new"
				r.Note = ""
				dirty = append(dirty, *r)
			}
			continue
		}
		used[f.File] = true
		samePath := r.FilePath != "" && pathKey(r.FilePath) == pathKey(f.File)
		changed := r.FilePath != f.File || r.FileName != f.Name || r.FileSize != itoa(f.Size) || r.FileDate != f.Date
		r.FilePath, r.FileName = f.File, f.Name
		r.FileSize, r.FileDate = itoa(f.Size), f.Date
		addedAtChanged := false
		if r.FileAddedAt == "" {
			// 已有同一路径的旧文件：用文件修改时间做历史回填；
			// 新绑定/换了文件：以这次扫描发现的时间作为入库时间。
			if samePath && f.Date != "" {
				r.FileAddedAt = f.Date
			} else {
				r.FileAddedAt = now
			}
			addedAtChanged = true
		}
		if changed || addedAtChanged {
			dirty = append(dirty, *r)
		}
		found++
		if r.Status != "done" && r.Status != "recycled" {
			r.Status = "done"
			r.Note = "auto:file"
			dirty = append(dirty, *r)
		}
	}
	for key, f := range idx.Files {
		if !ledger[key] {
			orphans = append(orphans, f)
		}
	}
	return dedupe(dirty), found, orphans
}

// dedupe 同一行可能被「文件字段变化」和「状态变化」各加一次。
// 必须保留最后一次：状态变化发生在文件字段之后，保留第一次会丢掉 done。
func dedupe(rows []model.Row) []model.Row {
	pos := make(map[string]int, len(rows))
	out := make([]model.Row, 0, len(rows))
	for _, r := range rows {
		if i, ok := pos[r.Token]; ok {
			out[i] = r
			continue
		}
		pos[r.Token] = len(out)
		out = append(out, r)
	}
	return out
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
