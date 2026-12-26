package api

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/scan"
)

var dupSuffix = regexp.MustCompile(`\s*\(\d+\)\s*$`)

// ---------- 项目 / 本地导入 ----------

func (s *Server) handleProjectOpen(w http.ResponseWriter, r *http.Request) {
	if err := openPath(s.paths.Root); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": s.paths.Root})
}

func (s *Server) handleProjectImport(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	added, skipped, err := s.importProjectFiles()
	if err != nil {
		bad(w, err.Error())
		return
	}
	// 识别已有文件不只是「补新行」：台账里已有、但还没绑文件的条目也要同步绑定。
	changed, err := s.Scan(false)
	if err != nil {
		bad(w, err.Error())
		return
	}
	s.logbuf.Add("project", fmt.Sprintf("识别已有媒体：新增 %d，跳过 %d，绑定 %d", added, skipped, changed))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": added, "skipped": skipped, "changed": changed})
}

// isScannedLocal 判断是否是「识别已有文件」创建的临时 local 行。
func isScannedLocal(r model.Row) bool {
	if !strings.EqualFold(r.Source, "local") || strings.TrimSpace(r.URL) != "" || strings.TrimSpace(r.SourceID) == "" {
		return false
	}
	return r.Note == "scan:init" || r.Note == "auto:file"
}

// dedupeScannedRows 把迅雷等外部下载留下的 local 重复行合并回真实台账行。
// 只处理 local + scan:init/auto:file 的行，避免误删用户手动导入的本地文件。
func dedupeScannedRows(rows []model.Row) (kept []model.Row, extraDirty []model.Row, removed []string) {
	sidCount := map[string]int{}
	for i := range rows {
		if isScannedLocal(rows[i]) {
			continue
		}
		if sid := strings.ToLower(strings.TrimSpace(rows[i].SourceID)); sid != "" {
			sidCount[sid]++
		}
	}
	canonical := map[string]int{}
	canonicalLower := map[string]int{}
	for i := range rows {
		r := &rows[i]
		if isScannedLocal(*r) {
			continue
		}
		if sid := strings.ToLower(strings.TrimSpace(r.SourceID)); sid != "" && sidCount[sid] == 1 {
			canonical["sid:"+sid] = i
		}
		canonical["tok:"+r.Token] = i
		canonicalLower["tok:"+strings.ToLower(r.Token)] = i
		if uid := strings.ToLower(model.MediaUID(r.Source, r.SourceID, r.Token)); uid != "" {
			canonical["uid:"+uid] = i
		}
	}

	removedSet := map[string]bool{}
	for i := range rows {
		r := &rows[i]
		if !isScannedLocal(*r) {
			kept = append(kept, *r)
			continue
		}
		idx := -1
		if sid := strings.ToLower(strings.TrimSpace(r.SourceID)); sid != "" {
			if j, ok := canonical["sid:"+sid]; ok && j != i {
				idx = j
			}
		}
		if idx < 0 {
			j, ok := canonical["tok:"+r.Token]
			if !ok {
				j, ok = canonicalLower["tok:"+strings.ToLower(r.Token)]
			}
			if ok && j != i {
				idx = j
			}
		}
		if idx < 0 {
			kept = append(kept, *r)
			continue
		}
		c := &rows[idx]
		if c.FileName == "" && r.FileName != "" {
			c.FileName, c.FilePath, c.FileSize, c.FileDate = r.FileName, r.FilePath, r.FileSize, r.FileDate
			if c.Status != "recycled" {
				c.Status = "done"
				c.Note = "auto:file"
			}
			extraDirty = append(extraDirty, *c)
		}
		removed = append(removed, r.Token)
		removedSet[r.Token] = true
		removedSet[strings.ToLower(r.Token)] = true
	}
	if len(removedSet) > 0 {
		filtered := extraDirty[:0]
		for _, r := range extraDirty {
			if !removedSet[r.Token] && !removedSet[strings.ToLower(r.Token)] {
				filtered = append(filtered, r)
			}
		}
		extraDirty = filtered
	}
	return kept, extraDirty, removed
}

func dedupeDirty(rows []model.Row) []model.Row {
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

// importProjectFiles 扫描 media/ 里台账没有的 mp4，补成 done 记录。
func (s *Server) importProjectFiles() (int, int, error) {
	files := walkMP4(s.paths.Content, 4)
	if len(files) == 0 {
		return 0, 0, nil
	}
	s.mu.RLock()
	known := make(map[string]bool, len(s.rows)*4)
	for i := range s.rows {
		// token / MediaUID / source_id / 链接文件名都算「台账已有」，
		// 迅雷把文件存成 source_id 时不能再新建一条 local 重复行。
		for _, key := range scan.SourceKeys(s.rows[i]) {
			known[key] = true
		}
	}
	s.mu.RUnlock()

	now := time.Now().Format("2006-01-02 15:04:05")
	var addedRows []model.Row
	skipped := 0
	for _, f := range files {
		stem := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		stem = dupSuffix.ReplaceAllString(stem, "")
		if stem == "" {
			continue
		}
		full := strings.ToLower(stem)
		display := stem
		source := ""
		native := stem
		token := stem
		if src, rest, ok := medialayout.ParseFlat(stem); ok && s.knownSourceTag(src) {
			source, display, native = src, rest, rest
			if src == "local" {
				token = rest
			} else {
				token = src + "@" + rest
			}
		}
		if known[full] || (source != "" && known[strings.ToLower(display)]) {
			skipped++
			continue
		}
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		if source == "" {
			source, native = s.tokenSource(stem)
		}
		addedRows = append(addedRows, model.Row{
			Token: token, Status: "done", Source: source, SourceID: native,
			Site: "local", Title: display, Note: "scan:init",
			FileName: filepath.Base(f), FilePath: f,
			FileSize:    strconv.FormatInt(st.Size(), 10),
			FileDate:    st.ModTime().Format("2006-01-02 15:04:05"),
			FileAddedAt: now,
			FirstSeen:   now, LastSeen: now, DownloadKind: "http",
		})
		known[strings.ToLower(token)] = true
	}
	if len(addedRows) == 0 {
		return 0, skipped, nil
	}
	if err := s.st.UpsertRows(addedRows); err != nil {
		return 0, skipped, err
	}
	s.mu.Lock()
	s.rows = append(s.rows, addedRows...)
	s.rev++
	s.rowsRev++
	s.mu.Unlock()
	tokens := make([]string, 0, len(addedRows))
	for _, row := range addedRows {
		tokens = append(tokens, row.Token)
	}
	go s.fillMediaInfos(tokens)
	return len(addedRows), skipped, nil
}

func (s *Server) tokenSource(token string) (string, string) {
	if i := strings.Index(token, "@"); i > 0 {
		prefix := strings.ToLower(token[:i])
		if _, ok := s.reg.Manifest(prefix); ok {
			return prefix, token[i+1:]
		}
	}
	return "local", token
}

// knownSourceTag 判断扁平文件名里的来源标签是否是可识别的已知来源。
// 标签只用于导入时恢复归类，不作为媒体身份；未知标签按 local 处理。
func (s *Server) knownSourceTag(tag string) bool {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "local", "web", "other":
		return true
	}
	if s.reg == nil {
		return false
	}
	_, ok := s.reg.Manifest(strings.ToLower(strings.TrimSpace(tag)))
	return ok
}

// flatImportName 计算外部导入文件在媒体根的扁平落点名。
func (s *Server) flatImportName(base string) (fileName, source string) {
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	stem = dupSuffix.ReplaceAllString(stem, "")
	if src, rest, ok := medialayout.ParseFlat(stem); ok && s.knownSourceTag(src) {
		return medialayout.FileName(src, rest), src
	}
	return medialayout.FileName("local", stem), "local"
}

func walkMP4(root string, maxDepth int) []string {
	var out []string
	if root == "" {
		return out
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		if d.IsDir() {
			if rel != "." && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if rel != "." && strings.Count(rel, string(os.PathSeparator)) >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".mp4") {
			out = append(out, path)
		}
		return nil
	})
	return out
}

func (s *Server) handleImportLocal(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	var body struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	src := strings.TrimSpace(body.Path)
	if src == "" {
		bad(w, "请填写本地视频文件夹")
		return
	}
	abs, err := filepath.Abs(src)
	if err != nil {
		bad(w, "路径不合法: "+src)
		return
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		bad(w, "文件夹不存在: "+abs)
		return
	}
	content := filepath.Clean(s.paths.Content)
	if strings.EqualFold(abs, content) || strings.HasPrefix(strings.ToLower(abs)+string(os.PathSeparator), strings.ToLower(content)+string(os.PathSeparator)) {
		bad(w, "源文件夹在媒体目录内，不能导入自身")
		return
	}
	files := walkMP4(abs, 4)
	if len(files) == 0 {
		bad(w, "该文件夹里没有 mp4: "+abs)
		return
	}
	dest := s.paths.Content
	if err := os.MkdirAll(dest, 0o755); err != nil {
		bad(w, err.Error())
		return
	}
	moved, skipped, failed := 0, 0, 0
	for _, f := range files {
		name, _ := s.flatImportName(filepath.Base(f))
		target := filepath.Join(dest, name)
		legacy := filepath.Join(dest, "local", filepath.Base(f))
		dup := false
		for _, existing := range []string{target, legacy} {
			if old, err := os.Stat(existing); err == nil && !old.IsDir() {
				dup = true
				if fi, err := os.Stat(f); err == nil && fi.Size() == old.Size() {
					_ = os.Remove(f)
					moved++
				} else {
					skipped++
				}
				break
			}
		}
		if dup {
			continue
		}
		if err := moveFile(f, target); err != nil {
			failed++
		} else {
			moved++
		}
	}
	added, _, err := s.importProjectFiles()
	if err != nil {
		bad(w, err.Error())
		return
	}
	changed, err := s.Scan(false)
	if err != nil {
		bad(w, err.Error())
		return
	}
	s.logbuf.Add("import", fmt.Sprintf("本地导入：移动 %d 个，新增 %d 条，绑定 %d 条", moved, added, changed))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "moved": moved, "skipped": skipped, "failed": failed,
		"added": added, "changed": changed, "covers": 0, "dir": dest,
	})
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	return os.Remove(src)
}
