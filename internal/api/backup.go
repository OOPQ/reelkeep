package api

import (
	"net/http"

	"github.com/OOPQ/reelkeep/internal/backup"
)

func (s *Server) handleBackupList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "dir": backup.Dir(s.paths), "items": backup.List(s.paths),
	})
}

func (s *Server) handleBackupCreate(w http.ResponseWriter, r *http.Request) {
	info, err := backup.Create(s.paths, s.st, "manual")
	if err != nil {
		bad(w, err.Error())
		return
	}
	s.logbuf.Add("backup", "已创建数据库备份: "+info.Name)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": info, "items": backup.List(s.paths)})
}
