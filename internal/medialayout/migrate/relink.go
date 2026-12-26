package migrate

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/model"
)

// Relink 根据数据库恢复前保存的位置对照表，把缺失文件的条目重新指向磁盘上的实际文件。
// 只补文件字段，不改标题/分类/评分等业务字段，也不删除任何文件。
// rows 会被就地修改；返回需要写回数据库的脏行与总更新数。
func Relink(locs []backup.MediaLocation, rows []model.Row) (dirty []model.Row, updated int) {
	if len(locs) == 0 {
		return nil, 0
	}
	byUID := make(map[string]backup.MediaLocation, len(locs))
	byToken := make(map[string]backup.MediaLocation, len(locs))
	for _, l := range locs {
		if l.UID != "" {
			byUID[strings.ToLower(l.UID)] = l
		}
		if l.Token != "" {
			byToken[strings.ToLower(l.Token)] = l
		}
	}
	owned := make(map[string]bool, len(rows))
	for i := range rows {
		if p := normPath(rows[i].FilePath); p != "" {
			owned[p] = true
		}
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	for i := range rows {
		r := &rows[i]
		if p := strings.TrimSpace(r.FilePath); p != "" && fileExists(p) {
			continue
		}
		uid := strings.TrimSpace(r.UID)
		if uid == "" {
			uid = model.MediaUID(r.Source, r.SourceID, r.Token)
		}
		loc, ok := byUID[strings.ToLower(uid)]
		if !ok {
			loc, ok = byToken[strings.ToLower(r.Token)]
		}
		if !ok || loc.Path == "" || !fileExists(loc.Path) || owned[normPath(loc.Path)] {
			continue
		}
		st, err := os.Stat(loc.Path)
		if err != nil || st.IsDir() {
			continue
		}
		r.FilePath = loc.Path
		r.FileName = filepath.Base(loc.Path)
		r.FileSize = strconv.FormatInt(st.Size(), 10)
		r.FileDate = st.ModTime().Format("2006-01-02 15:04:05")
		if r.Status == "" || r.Status == "new" {
			r.Status, r.Note = "done", "auto:file"
		}
		if r.FileAddedAt == "" {
			r.FileAddedAt = now
		}
		owned[normPath(loc.Path)] = true
		dirty = append(dirty, *r)
	}
	return dirty, len(dirty)
}
