package migrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func pathUnderRoot(root, p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func normPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return strings.ToLower(filepath.Clean(p))
}

func fileExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func taken(target string, used map[string]bool, owner map[string]string, token string) bool {
	if used[normPath(target)] {
		return true
	}
	if tok, ok := owner[normPath(target)]; ok && tok != token {
		return true
	}
	if _, err := os.Stat(target); err == nil {
		// 目标位置已存在文件：只要它不是这个条目自己的旧路径，就算被占用。
		return true
	}
	return false
}

// Run 逐项推进日志。返回本次提交（DB 已指向新位置）的条目数。
func (s *Service) Run(j *Journal, scanAfter bool) int {
	touched := 0
	now := func() string { return time.Now().Format("2006-01-02 15:04:05") }
	save := func() {
		if err := s.SaveJournal(j); err != nil {
			s.log("repair", "保存媒体布局日志失败: "+err.Error())
		}
	}
	rename := func(oldPath, newPath string) error {
		if normPath(oldPath) == normPath(newPath) {
			return nil
		}
		if _, err := os.Stat(newPath); err == nil {
			return fmt.Errorf("目标已存在，未覆盖: %s", newPath)
		}
		if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
			return err
		}
		var lastErr error
		for i := 0; i < 4; i++ {
			if err := os.Rename(oldPath, newPath); err == nil {
				return nil
			} else {
				lastErr = err
			}
			time.Sleep(150 * time.Millisecond)
		}
		return lastErr
	}

	for i := range j.Items {
		it := &j.Items[i]
		switch it.State {
		case "committed", "rolled_back", "skipped":
			continue
		case "conflict":
			continue
		}
		// 已经是 moved，或 pending/failed 但新位置已经有文件（上次写完日志前崩溃）。
		if fileExists(it.NewPath) && !fileExists(it.OldPath) {
			it.State = "moved"
		}
		if it.State == "moved" {
			if err := s.commitItem(it, now()); err != nil {
				it.State, it.Error = "failed", err.Error()
				save()
				continue
			}
			it.State, it.Error = "committed", ""
			save()
			touched++
			continue
		}
		// pending / failed：旧文件必须仍在。
		st, err := os.Stat(it.OldPath)
		if err != nil || st.IsDir() {
			it.State, it.Error = "failed", "源文件不存在或不可读"
			save()
			continue
		}
		if fileExists(it.NewPath) {
			it.State, it.Error = "conflict", "新旧位置同时存在文件，未覆盖"
			save()
			continue
		}
		it.Size, it.Mtime = st.Size(), st.ModTime().Format("2006-01-02 15:04:05")
		if err := rename(it.OldPath, it.NewPath); err != nil {
			it.State, it.Error = "failed", err.Error()
			save()
			continue
		}
		it.State, it.Error = "moved", ""
		save()
		if err := s.commitItem(it, now()); err != nil {
			it.State, it.Error = "failed", err.Error()
			save()
			continue
		}
		it.State, it.Error = "committed", ""
		save()
		touched++
	}

	for i := range j.Parts {
		p := &j.Parts[i]
		if p.State == "moved" || p.State == "committed" || p.State == "conflict" || p.State == "rolled_back" {
			continue
		}
		if fileExists(p.NewPath) && !fileExists(p.OldPath) {
			p.State, p.Error = "moved", ""
			save()
			continue
		}
		if fileExists(p.NewPath) {
			p.State, p.Error = "conflict", "新工作区已有同名文件，未覆盖"
			save()
			continue
		}
		if !fileExists(p.OldPath) {
			// 源工作文件已经不在（下载器/用户清理），不能再继续。
			p.State, p.Error = "skipped", "旧工作文件已不存在"
			save()
			continue
		}
		if err := rename(p.OldPath, p.NewPath); err != nil {
			p.State, p.Error = "failed", err.Error()
			save()
			continue
		}
		p.State, p.Error = "moved", ""
		save()
	}

	failed := false
	for _, it := range j.Items {
		if it.State == "failed" || it.State == "conflict" || it.State == "pending" || it.State == "moved" {
			failed = true
		}
	}
	for _, p := range j.Parts {
		if p.State == "failed" || p.State == "conflict" || p.State == "pending" {
			failed = true
		}
	}
	if failed {
		j.State = "failed"
	} else {
		j.State = "completed"
		j.FinishedAt = now()
	}
	save()

	if scanAfter {
		s.reload()
	}
	return touched
}

// commitItem 在文件已经移动到新位置后，把路径写回数据库与带路径的压缩任务记录。
func (s *Service) commitItem(it *Item, now string) error {
	if s.opt.Store == nil {
		return errors.New("没有数据库")
	}
	row, ok, err := s.opt.Store.GetRow(it.Token)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("台账条目已不存在")
	}
	st, err := os.Stat(it.NewPath)
	if err != nil || st.IsDir() {
		return errors.New("新位置文件不可读")
	}
	oldNorm, newNorm, curNorm := normPath(it.OldPath), normPath(it.NewPath), normPath(row.FilePath)
	if curNorm != newNorm && curNorm != oldNorm && curNorm != "" {
		return errors.New("条目路径已被其他操作修改，未覆盖")
	}
	size := fmt.Sprintf("%d", st.Size())
	date := st.ModTime().Format("2006-01-02 15:04:05")
	if curNorm != newNorm || row.FileName != filepath.Base(it.NewPath) || row.FileSize != size || row.FileDate != date {
		if err := s.opt.Store.SetMediaPath(row.Token, filepath.Base(it.NewPath), it.NewPath, size, date); err != nil {
			return err
		}
	}
	if err := s.opt.Store.RewriteMediaJobPaths(map[string]string{it.OldPath: it.NewPath}); err != nil {
		s.log("repair", "更新压缩任务路径失败: "+err.Error())
	}
	return nil
}
