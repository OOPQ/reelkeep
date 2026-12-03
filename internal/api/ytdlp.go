package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

func (s *Server) handleYtDlpStatus(w http.ResponseWriter, r *http.Request) {
	c := s.ytClient()
	if c == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "path": "", "error": "yt-dlp 未初始化"})
		return
	}
	out := map[string]any{
		"ok": true, "available": c.Available(), "path": c.Path(), "version": "",
		"jsRuntime": c.JSRuntime(), "cookiesSet": c.Cookies() != "",
		"impersonate": c.Impersonate(), "cookiesFromBrowser": c.CookiesFromBrowser(),
		"qualities": []string{"best", "2160", "1440", "1080", "720", "480"},
		"subtitles": true,
	}
	if c.Available() {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		if v, err := c.Version(ctx); err != nil {
			out["error"] = err.Error()
		} else {
			out["version"] = v
		}
	} else {
		out["error"] = ytdlp.ErrNotInstalled.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleYtDlpInstall(w http.ResponseWriter, r *http.Request) {
	if !s.ytMu.TryLock() {
		bad(w, "yt-dlp 正在安装，请稍候")
		return
	}
	defer s.ytMu.Unlock()

	// force=1 表示「更新」：即使已经装了也重新下载最新版，
	// 否则旧版才会踩到的解析分支永远修不掉。
	force := r.URL.Query().Get("force") == "1"
	// 已经装好就不重复下载，避免网络不好时点一下反而报错。
	if c := s.ytClient(); c != nil && c.Available() && !force {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		v, err := c.Version(ctx)
		cancel()
		if err == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": true, "path": c.Path(), "version": v, "already": true,
			})
			return
		}
	}

	// 更新前记下旧版本，装完回给前端做对比。
	oldVersion := ""
	if c := s.ytClient(); c != nil && c.Available() {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		if v, err := c.Version(ctx); err == nil {
			oldVersion = v
		}
		cancel()
	}

	s.mu.RLock()
	proxy := netproxy.NewConfig(s.settings.ProxyMode, s.settings.Proxy).Effective().URLString()
	s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	path, err := ytdlp.Install(ctx, proxy)
	if err != nil {
		bad(w, err.Error())
		return
	}
	path = strings.TrimSpace(path)

	s.cfgMu.Lock()
	s.mu.Lock()
	cfg := s.settings
	cfg.YtDlpPath = path
	s.settings = cfg
	c := s.ytdlp
	s.mu.Unlock()
	if err := config.SaveSettings(s.paths, cfg); err != nil {
		s.cfgMu.Unlock()
		bad(w, err.Error())
		return
	}
	s.cfgMu.Unlock()

	if c != nil {
		c.SetPath(path)
	}
	s.applyDownloadSettings(cfg)
	newVersion := ""
	if c != nil {
		vctx, vcancel := context.WithTimeout(context.Background(), 8*time.Second)
		if v, err := c.Version(vctx); err == nil {
			newVersion = v
		}
		vcancel()
	}
	s.logbuf.Add("ytdlp", "已安装 yt-dlp: "+path)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "path": path, "version": newVersion, "previousVersion": oldVersion,
	})
}
