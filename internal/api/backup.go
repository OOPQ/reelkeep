package api

import (
	"net/http"
	"os"
	"time"

	"github.com/OOPQ/reelkeep/internal/backup"
)

func (s *Server) handleBackupList(w http.ResponseWriter, r *http.Request) {
	pending, hasPending := backup.PendingRestore(s.paths)
	out := map[string]any{
		"ok": true, "dir": backup.Dir(s.paths), "items": backup.List(s.paths),
	}
	if hasPending {
		out["pending"] = pending
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBackupCreate(w http.ResponseWriter, r *http.Request) {
	info, err := backup.Create(s.paths, s.st, "manual")
	if err != nil {
		bad(w, err.Error())
		return
	}
	s.logbuf.Add("backup", "已创建数据库备份: "+info.Name)
	s.invalidateStorageOverview()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": info, "items": backup.List(s.paths)})
}

func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if err := backup.PrepareRestore(s.paths, body.Name); err != nil {
		bad(w, err.Error())
		return
	}
	s.logbuf.Add("backup", "已准备恢复备份: "+body.Name)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restartRequired": true})
}

func (s *Server) handleBackupCancel(w http.ResponseWriter, r *http.Request) {
	if err := backup.CancelPending(s.paths); err != nil && !os.IsNotExist(err) {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAppQuit(w http.ResponseWriter, r *http.Request) {
	if !s.desktop {
		bad(w, "当前不是桌面窗口，请关闭程序后重新打开")
		return
	}
	win := s.window()
	if win == nil {
		bad(w, "窗口不可用")
		return
	}
	go func() {
		time.Sleep(250 * time.Millisecond)
		win.Close()
	}()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
