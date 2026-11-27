package backup

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
)

type Pending struct {
	Name        string `json:"name"`
	RequestedAt string `json:"requestedAt"`
}

func pendingPath(paths config.Paths) string {
	return filepath.Join(paths.DataDir, "restore.pending")
}

func PendingRestore(paths config.Paths) (Pending, bool) {
	b, err := os.ReadFile(pendingPath(paths))
	if err != nil {
		return Pending{}, false
	}
	var p Pending
	if json.Unmarshal(b, &p) != nil || p.Name == "" {
		return Pending{}, false
	}
	return p, true
}

func validateName(paths config.Paths, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || filepath.Base(name) != name || !strings.HasSuffix(strings.ToLower(name), ".db") {
		return "", fmt.Errorf("备份文件名不合法")
	}
	p := filepath.Join(Dir(paths), name)
	if st, err := os.Stat(p); err != nil || st.IsDir() || st.Size() == 0 {
		return "", fmt.Errorf("备份不存在或为空: %s", name)
	}
	return p, nil
}

// PrepareRestore 只写入待恢复标记；实际替换在下次启动、打开数据库之前执行。
func PrepareRestore(paths config.Paths, name string) error {
	if _, err := validateName(paths, name); err != nil {
		return err
	}
	p := Pending{Name: filepath.Base(name), RequestedAt: time.Now().Format("2006-01-02 15:04:05")}
	b, _ := json.MarshalIndent(p, "", "  ")
	return os.WriteFile(pendingPath(paths), b, 0o644)
}

func CancelPending(paths config.Paths) error {
	return os.Remove(pendingPath(paths))
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// ApplyPending 在 store.Open 之前替换数据库；替换前会把当前数据库另存一份。
func ApplyPending(paths config.Paths) (Pending, error) {
	p, ok := PendingRestore(paths)
	if !ok {
		return Pending{}, nil
	}
	src, err := validateName(paths, p.Name)
	if err != nil {
		return p, err
	}
	if err := os.MkdirAll(Dir(paths), 0o755); err != nil {
		return p, err
	}
	pre := filepath.Join(Dir(paths), "data-"+time.Now().Format("20060102-150405")+"-pre-restore.db")
	if _, err := os.Stat(paths.Database); err == nil {
		if err := copyFile(paths.Database, pre); err != nil {
			return p, fmt.Errorf("保存恢复前数据库失败: %w", err)
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			if _, err := os.Stat(paths.Database + suffix); err == nil {
				_ = copyFile(paths.Database+suffix, pre+suffix)
			}
		}
	}
	tmp := paths.Database + ".restore-tmp"
	if err := copyFile(src, tmp); err != nil {
		_ = os.Remove(tmp)
		return p, fmt.Errorf("准备恢复文件失败: %w", err)
	}
	_ = os.Remove(paths.Database)
	_ = os.Remove(paths.Database + "-wal")
	_ = os.Remove(paths.Database + "-shm")
	if err := os.Rename(tmp, paths.Database); err != nil {
		_ = os.Remove(tmp)
		if _, statErr := os.Stat(paths.Database); os.IsNotExist(statErr) {
			_ = copyFile(pre, paths.Database)
		}
		return p, fmt.Errorf("替换数据库失败: %w", err)
	}
	_ = os.Remove(pendingPath(paths))
	return p, nil
}
