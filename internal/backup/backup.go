// Package backup 管理项目数据库的一致性快照。
package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/store"
)

type Info struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	ModifiedAt string `json:"modifiedAt"`
}

const keep = 10

func Dir(paths config.Paths) string {
	return filepath.Join(paths.DataDir, "backups")
}

func List(paths config.Paths) []Info {
	entries, err := os.ReadDir(Dir(paths))
	if err != nil {
		return []Info{}
	}
	out := make([]Info, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".db") {
			continue
		}
		p := filepath.Join(Dir(paths), entry.Name())
		st, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, Info{Name: entry.Name(), Path: p, Size: st.Size(), ModifiedAt: st.ModTime().Format("2006-01-02 15:04:05")})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModifiedAt > out[j].ModifiedAt })
	return out
}

func Create(paths config.Paths, st *store.Store, reason string) (Info, error) {
	if err := os.MkdirAll(Dir(paths), 0o755); err != nil {
		return Info{}, err
	}
	reason = sanitize(reason)
	if reason == "" {
		reason = "manual"
	}
	base := "data-" + time.Now().Format("20060102-150405") + "-" + reason
	path := filepath.Join(Dir(paths), base+".db")
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		path = filepath.Join(Dir(paths), fmt.Sprintf("%s-%d.db", base, i))
	}
	if err := st.BackupTo(path); err != nil {
		_ = os.Remove(path)
		return Info{}, err
	}
	prune(paths)
	info := Info{Name: filepath.Base(path), Path: path}
	if st, err := os.Stat(path); err == nil {
		info.Size, info.ModifiedAt = st.Size(), st.ModTime().Format("2006-01-02 15:04:05")
	}
	return info, nil
}

// Auto 每天最多创建一次自动备份。
func Auto(paths config.Paths, st *store.Store) (Info, bool, error) {
	list := List(paths)
	if len(list) > 0 {
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", list[0].ModifiedAt, time.Local); err == nil && time.Since(t) < 24*time.Hour {
			return Info{}, false, nil
		}
	}
	info, err := Create(paths, st, "auto")
	return info, err == nil, err
}

func prune(paths config.Paths) {
	list := List(paths)
	for i := keep; i < len(list); i++ {
		_ = os.Remove(list[i].Path)
	}
}

func sanitize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() > 24 {
		return b.String()[:24]
	}
	return b.String()
}
