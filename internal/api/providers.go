package api

import (
	"context"
	"net/http"
	"time"

	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

// handleProviders 返回 Provider 引擎状态 + 当前可用列表源。
func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	c := s.ytClient()
	engine := map[string]any{
		"available": false, "path": "", "version": "", "jsRuntime": "", "cookiesSet": false,
	}
	if c == nil {
		engine["error"] = "yt-dlp 未初始化"
	} else {
		engine["available"] = c.Available()
		engine["path"] = c.Path()
		engine["jsRuntime"] = c.JSRuntime()
		engine["cookiesSet"] = c.Cookies() != ""
		if c.Available() {
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			if v, err := c.Version(ctx); err == nil {
				engine["version"] = v
			} else {
				engine["error"] = err.Error()
			}
			cancel()
		} else {
			engine["error"] = ytdlp.ErrNotInstalled.Error()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"ytdlp":       engine,
		"listSources": s.reg.ListSources(),
	})
}
