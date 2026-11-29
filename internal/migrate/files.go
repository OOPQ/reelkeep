package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileRename 记录一次缓存文件改名，供 rollback 反向恢复。
type FileRename struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// RenameTokenFiles 迁移按 token 命名的缓存文件：
//   - covers/thumbs: <token>.jpg
//   - snapshots: <token>_<time>.jpg
//
// 数据库迁移成功后再调用；失败只记录警告，不回滚台账迁移。
func RenameTokenFiles(plan *Plan, coverDirs []string, snapshotDir string) (int, []FileRename, []string) {
	if plan == nil {
		return 0, nil, nil
	}
	renamed := 0
	var pairs []FileRename
	var errs []string
	for _, c := range plan.Changes {
		if c.OldToken == "" || c.NewToken == "" || c.OldToken == c.NewToken {
			continue
		}
		for _, dir := range coverDirs {
			if dir == "" {
				continue
			}
			oldPath := filepath.Join(dir, c.OldToken+".jpg")
			newPath := filepath.Join(dir, c.NewToken+".jpg")
			if _, err := os.Stat(oldPath); err != nil {
				continue
			}
			if _, err := os.Stat(newPath); err == nil {
				// 新 token 已有缓存，删掉旧文件即可；仍记录，rollback 可清理新文件。
				if err := os.Remove(oldPath); err != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", oldPath, err))
				} else {
					renamed++
					pairs = append(pairs, FileRename{Old: oldPath, New: newPath})
				}
				continue
			}
			if err := os.Rename(oldPath, newPath); err != nil {
				errs = append(errs, fmt.Sprintf("%s -> %s: %v", oldPath, newPath, err))
				continue
			}
			renamed++
			pairs = append(pairs, FileRename{Old: oldPath, New: newPath})
		}
		if snapshotDir == "" {
			continue
		}
		entries, err := os.ReadDir(snapshotDir)
		if err != nil {
			continue
		}
		prefix := c.OldToken + "_"
		for _, e := range entries {
			if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
				continue
			}
			oldPath := filepath.Join(snapshotDir, e.Name())
			newName := c.NewToken + strings.TrimPrefix(e.Name(), c.OldToken)
			newPath := filepath.Join(snapshotDir, newName)
			if _, err := os.Stat(newPath); err == nil {
				if err := os.Remove(oldPath); err != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", oldPath, err))
				} else {
					renamed++
					pairs = append(pairs, FileRename{Old: oldPath, New: newPath})
				}
				continue
			}
			if err := os.Rename(oldPath, newPath); err != nil {
				errs = append(errs, fmt.Sprintf("%s -> %s: %v", oldPath, newPath, err))
				continue
			}
			renamed++
			pairs = append(pairs, FileRename{Old: oldPath, New: newPath})
		}
	}
	return renamed, pairs, errs
}

// RollbackFileRenames 按 RenameTokenFiles 的记录反向改名。
func RollbackFileRenames(pairs []FileRename) (int, []string) {
	restored := 0
	var errs []string
	for _, p := range pairs {
		if p.Old == "" || p.New == "" {
			continue
		}
		if _, err := os.Stat(p.New); err != nil {
			continue
		}
		if _, err := os.Stat(p.Old); err == nil {
			// 旧文件已存在，保留旧文件，清理新 token 副本。
			if err := os.Remove(p.New); err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", p.New, err))
			}
			continue
		}
		if err := os.Rename(p.New, p.Old); err != nil {
			errs = append(errs, fmt.Sprintf("%s -> %s: %v", p.New, p.Old, err))
			continue
		}
		restored++
	}
	return restored, errs
}
