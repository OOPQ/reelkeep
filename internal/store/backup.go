package store

import (
	"fmt"
	"os"
	"strings"
)

// BackupTo 用 SQLite VACUUM INTO 生成一致性快照（包含 WAL 中已提交的数据）。
func (s *Store) BackupTo(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("备份路径为空")
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("备份目标已存在: %s", path)
	}
	q := strings.ReplaceAll(path, "'", "''")
	_, err := s.db.Exec(`VACUUM INTO '` + q + `'`)
	return err
}
