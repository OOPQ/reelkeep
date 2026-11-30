package api

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/update"
)

func (s *Server) updateDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "updates")
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	current := s.version
	s.mu.RUnlock()
	if current == "" {
		current = "0.0.0-dev"
	}
	dir := s.updateDir()
	previous, canRollback := update.PreviousInstaller(dir, current)
	state, hasState := update.ReadState(s.paths.DataDir)
	reason := ""
	if !canRollback {
		reason = "没有找到上一版安装包"
	} else if !hasState || state.BackupName == "" {
		reason = "没有更新前数据库备份，无法安全回滚"
		canRollback = false
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "current": current,
		"canRollback": canRollback, "reason": reason,
		"previous":   map[string]any{"version": previous.Version, "path": previous.Path, "modTime": previous.ModTime},
		"lastUpdate": state, "hasLastUpdate": hasState,
		"signatureConfigured": update.PublicKey != "", "signatureRequired": update.SignatureRequired(),
	})
}

func (s *Server) handleUpdateRollback(w http.ResponseWriter, r *http.Request) {
	if !s.isDesktop() {
		bad(w, "回滚只支持桌面版")
		return
	}
	if runtime.GOOS != "windows" {
		bad(w, "回滚目前只支持 Windows")
		return
	}
	s.mu.RLock()
	current := s.version
	s.mu.RUnlock()
	previous, ok := update.PreviousInstaller(s.updateDir(), current)
	if !ok {
		conflict(w, "update_rollback_unavailable", "没有找到上一版安装包")
		return
	}
	state, hasState := update.ReadState(s.paths.DataDir)
	if !hasState || state.BackupName == "" {
		conflict(w, "update_rollback_unavailable", "没有更新前数据库备份，无法安全回滚")
		return
	}
	if err := backup.PrepareRestore(s.paths, state.BackupName); err != nil {
		bad(w, "准备恢复更新前数据库失败: "+err.Error())
		return
	}
	cmd := exec.Command(previous.Path, "/S")
	cmd.Dir = filepath.Dir(previous.Path)
	if err := cmd.Start(); err != nil {
		bad(w, "启动上一版安装程序失败: "+err.Error())
		return
	}
	_ = cmd.Process.Release()
	s.logbuf.Add("update", "已准备回滚到 "+previous.Version+"，并恢复更新前数据库")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": previous.Version, "backup": state.BackupName})
	go func() {
		time.Sleep(1500 * time.Millisecond)
		if win := s.window(); win != nil {
			win.Close()
		}
	}()
}
