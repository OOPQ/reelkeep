package api

import (
	"net/http"
	"strings"

	"github.com/OOPQ/reelkeep/internal/config"
)

func (s *Server) handleUIPrefsGet(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.Lock()
	prefs := make(map[string]string, len(s.settings.UIPrefs))
	for k, v := range s.settings.UIPrefs {
		prefs[k] = v
	}
	s.cfgMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "prefs": prefs})
}

func (s *Server) handleUIPrefsSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Prefs map[string]string `json:"prefs"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	if len(body.Prefs) > 50 {
		bad(w, "界面偏好项过多")
		return
	}
	clean := make(map[string]string, len(body.Prefs))
	total := 0
	for k, v := range body.Prefs {
		if !strings.HasPrefix(k, "pektino.") || len(k) > 80 {
			bad(w, "界面偏好键不合法")
			return
		}
		if len(v) > 64<<10 {
			bad(w, "界面偏好值过大")
			return
		}
		total += len(k) + len(v)
		clean[k] = v
	}
	if total > 256<<10 {
		bad(w, "界面偏好总大小过大")
		return
	}
	s.cfgMu.Lock()
	cfg := s.settings
	cfg.UIPrefs = clean
	s.settings = cfg
	err := config.SaveSettings(s.paths, cfg)
	s.cfgMu.Unlock()
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
