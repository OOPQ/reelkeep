package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Rollback 撤销最近一次布局迁移中仍保持迁移时状态的文件，返回移回数与跳过数。
// 调用方负责先检查阻塞条件并保存日志。
func (s *Service) Rollback(j *Journal) (restored, skipped int) {
	if s.opt.Store == nil {
		return 0, 0
	}
	for i := len(j.Items) - 1; i >= 0; i-- {
		it := &j.Items[i]
		if it.State != "committed" && it.State != "moved" && it.State != "failed" && it.State != "conflict" {
			continue
		}
		// 从未离开原位置（冲突/迁移失败）：对撤销而言已经处于原布局。
		if it.State == "conflict" || (it.State == "failed" && !fileExists(it.NewPath)) {
			if fileExists(it.OldPath) {
				it.State, it.Error = "rolled_back", ""
			} else {
				it.Error = "原位置与新位置都没有文件"
				skipped++
			}
			continue
		}
		if !fileExists(it.NewPath) {
			it.Error = "新位置文件不存在，无法撤销"
			skipped++
			continue
		}
		st, err := os.Stat(it.NewPath)
		if err != nil || st.IsDir() {
			it.Error = "新位置文件不可读，无法撤销"
			skipped++
			continue
		}
		if it.Size > 0 && st.Size() != it.Size {
			it.Error = "文件在迁移后被修改过（大小变化），未强行移回"
			skipped++
			continue
		}
		if fileExists(it.OldPath) {
			it.Error = "原位置已有文件，未覆盖"
			skipped++
			continue
		}
		row, ok, _ := s.opt.Store.GetRow(it.Token)
		if !ok || normPath(row.FilePath) != normPath(it.NewPath) {
			it.Error = "条目当前已指向其他文件，未撤销该项"
			skipped++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(it.OldPath), 0o755); err != nil {
			it.Error = "重建原目录失败: " + err.Error()
			skipped++
			continue
		}
		if err := os.Rename(it.NewPath, it.OldPath); err != nil {
			it.Error = "移回原位置失败: " + err.Error()
			skipped++
			continue
		}
		date := st.ModTime().Format("2006-01-02 15:04:05")
		if err := s.opt.Store.SetMediaPath(row.Token, filepath.Base(it.OldPath), it.OldPath, fmt.Sprintf("%d", st.Size()), date); err != nil {
			// 数据库没写回去：把文件移回来保持一致。
			_ = os.Rename(it.OldPath, it.NewPath)
			it.Error = "更新台账失败: " + err.Error()
			skipped++
			continue
		}
		_ = s.opt.Store.RewriteMediaJobPaths(map[string]string{it.NewPath: it.OldPath})
		it.State, it.Error = "rolled_back", ""
		restored++
	}
	for i := len(j.Parts) - 1; i >= 0; i-- {
		p := &j.Parts[i]
		if p.State == "conflict" || p.State == "failed" {
			if fileExists(p.OldPath) && !fileExists(p.NewPath) {
				p.State, p.Error = "rolled_back", ""
			}
			continue
		}
		if p.State != "moved" {
			continue
		}
		if !fileExists(p.NewPath) || fileExists(p.OldPath) {
			skipped++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p.OldPath), 0o755); err != nil {
			skipped++
			continue
		}
		if err := os.Rename(p.NewPath, p.OldPath); err != nil {
			skipped++
			continue
		}
		p.State, p.Error = "rolled_back", ""
	}
	if skipped == 0 {
		j.State = "rolled_back"
	} else {
		j.State = "failed"
	}
	j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	return restored, skipped
}
