package api

import (
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ---------- 播放 / 定位 ----------

func (s *Server) handlePlay(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token     string `json:"token"`
		Reveal    bool   `json:"reveal"`
		CountOnly bool   `json:"countOnly"`
		NoRecord  bool   `json:"noRecord"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	body.Token = s.st.ResolveToken(body.Token)
	s.mu.RLock()
	file, ok := resolveFileIn(s.rows, s.index, s.paths.Content, body.Token)
	s.mu.RUnlock()
	if !ok {
		bad(w, "本地还没有这个文件（先下载）")
		return
	}
	name := filepath.Base(file)
	if body.Reveal {
		if err := revealFile(file); err != nil {
			bad(w, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "file": file, "name": name})
		return
	}
	if !body.CountOnly {
		if err := openFile(file); err != nil {
			bad(w, err.Error())
			return
		}
	}
	var plays, lastPlay string
	if !body.NoRecord {
		plays, lastPlay = s.recordPlay(body.Token)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "file": file, "name": name, "plays": plays, "last_play": lastPlay,
	})
}

func (s *Server) handleReveal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	body.Token = s.st.ResolveToken(body.Token)
	s.mu.RLock()
	file, ok := resolveFileIn(s.rows, s.index, s.paths.Content, body.Token)
	s.mu.RUnlock()
	if !ok {
		// 文件已经丢失（无效条目）：退而打开它所在的目录，方便用户排查。
		if row, found := s.rowByToken(body.Token); found {
			p := strings.TrimSpace(row.FilePath)
			if p == "" && strings.TrimSpace(row.FileName) != "" {
				p = filepath.Join(s.paths.Content, row.FileName)
			}
			if p != "" {
				dir := filepath.Dir(p)
				if inside(s.paths.Content, dir) {
					if err := openPath(dir); err == nil {
						writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": dir})
						return
					}
				}
			}
		}
		bad(w, "本地还没有这个文件（先下载）")
		return
	}
	if err := revealFile(file); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": file})
}

func (s *Server) recordPlay(token string) (string, string) {
	now := time.Now().Format("2006-01-02 15:04:05")
	n, err := s.st.BumpPlayCount(token, now)
	if err != nil {
		return "", ""
	}
	s.ReloadRow(token)
	return n, now
}

func openFile(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

func revealFile(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer.exe", "/select,"+path).Start()
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(path)).Start()
	}
}
