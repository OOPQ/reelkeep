package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RenameTokenFiles 迁移按 token 命名的缓存文件：
//   - covers/thumbs: <token>.jpg
//   - snapshots: <token>_<time>.jpg
//
// 数据库迁移成功后再调用；失败只记录警告，不回滚台账迁移。
func RenameTokenFiles(plan *Plan, coverDirs []string, snapshotDir string) (int, []string) {
	if plan == nil {
		return 0, nil
	}
	renamed := 0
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
				// 新 token 已有缓存，删掉旧文件即可。
				if err := os.Remove(oldPath); err != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", oldPath, err))
				} else {
					renamed++
				}
				continue
			}
			if err := os.Rename(oldPath, newPath); err != nil {
				errs = append(errs, fmt.Sprintf("%s -> %s: %v", oldPath, newPath, err))
				continue
			}
			renamed++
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
				}
				continue
			}
			if err := os.Rename(oldPath, newPath); err != nil {
				errs = append(errs, fmt.Sprintf("%s -> %s: %v", oldPath, newPath, err))
				continue
			}
			renamed++
		}
	}
	return renamed, errs
}
