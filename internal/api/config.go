package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/download"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/source"
	autosource "github.com/OOPQ/reelkeep/internal/source/auto"
	websource "github.com/OOPQ/reelkeep/internal/source/web"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	var body struct {
		Proxy               *string   `json:"proxy"`
		ProxyMode           *string   `json:"proxyMode"`
		Concurrent          *int      `json:"concurrent"`
		FFmpegPath          *string   `json:"ffmpegPath"`
		YtDlpPath           *string   `json:"ytDlpPath"`
		YtDlpCookies        *string   `json:"ytDlpCookies"`
		YtDlpJSRuntime      *string   `json:"ytDlpJsRuntime"`
		YtDlpImpersonate    *string   `json:"ytDlpImpersonate"`
		YtDlpCookiesBrowser *string   `json:"ytDlpCookiesFromBrowser"`
		YtDlpQuality        *string   `json:"ytDlpQuality"`
		YtDlpSubtitles      *bool     `json:"ytDlpSubtitles"`
		YtDlpSubtitleLangs  *string   `json:"ytDlpSubtitleLangs"`
		RetryCount          *int      `json:"retryCount"`
		RetryDelay          *int      `json:"retryDelay"`
		HTTPLimitKB         *int      `json:"httpLimitKB"`
		HTTPConnections     *int      `json:"httpConnections"`
		PerSourceConcurrent *int      `json:"perSourceConcurrent"`
		PlayerVolume        *float64  `json:"playerVolume"`
		PlayerMuted         *bool     `json:"playerMuted"`
		PlayerPlayMode      *string   `json:"playerPlayMode"`
		CzkawkaPath         *string   `json:"czkawkaPath"`
		DedupeKeepPolicy    *string   `json:"dedupeKeepPolicy"`
		DedupeProtectedDirs *[]string `json:"dedupeProtectedDirs"`
		DedupeReferenceOnly *bool     `json:"dedupeReferenceOnly"`
		TorrentLimitKB      *int      `json:"torrentLimitKB"`
		TorrentBackend      *string   `json:"torrentBackend"`
		QbtURL              *string   `json:"qbtUrl"`
		QbtUser             *string   `json:"qbtUser"`
		QbtPass             *string   `json:"qbtPass"`
		YtDlpHandoff        *bool     `json:"ytDlpHandoff"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	s.mu.Lock()
	cfg := s.settings
	s.mu.Unlock()

	if body.ProxyMode != nil {
		mode := strings.ToLower(strings.TrimSpace(*body.ProxyMode))
		switch mode {
		case "system", "none", "manual":
			cfg.ProxyMode = mode
		default:
			bad(w, "代理模式只支持 system / none / manual")
			return
		}
	}
	if body.Proxy != nil {
		p := strings.TrimSpace(*body.Proxy)
		if p != "" {
			u, err := url.Parse(p)
			if err != nil || u.Scheme == "" || u.Host == "" {
				bad(w, "代理格式不对，例如 http://127.0.0.1:7890")
				return
			}
			switch strings.ToLower(u.Scheme) {
			case "http", "https", "socks5", "socks5h":
			default:
				bad(w, "代理只支持 http/https/socks5")
				return
			}
		}
		cfg.Proxy = p
	}
	if cfg.ProxyMode == "" {
		if cfg.Proxy != "" {
			cfg.ProxyMode = "manual"
		} else {
			cfg.ProxyMode = "system"
		}
	}
	if cfg.ProxyMode == "manual" && cfg.Proxy == "" {
		bad(w, "手动代理模式需要填写代理地址")
		return
	}
	if body.Concurrent != nil {
		if *body.Concurrent < 1 || *body.Concurrent > 16 {
			bad(w, "并发数必须在 1–16 之间")
			return
		}
		cfg.Concurrent = *body.Concurrent
	}
	if body.FFmpegPath != nil {
		p := strings.TrimSpace(*body.FFmpegPath)
		if p != "" {
			if st, err := os.Stat(p); err != nil || st.IsDir() {
				bad(w, "FFmpeg 路径不存在："+p)
				return
			}
		}
		cfg.FFmpegPath = p
	}
	if body.YtDlpPath != nil {
		p := strings.TrimSpace(*body.YtDlpPath)
		if p == "" {
			p = ytdlp.Find("")
		} else if st, err := os.Stat(p); err != nil || st.IsDir() {
			bad(w, "yt-dlp 路径不存在："+p)
			return
		}
		cfg.YtDlpPath = p
	}
	if body.YtDlpCookies != nil {
		p := strings.TrimSpace(*body.YtDlpCookies)
		if p != "" {
			// 只检查路径存在，不读取内容：Cookie 由 yt-dlp 自己解析。
			if st, err := os.Stat(p); err != nil || st.IsDir() {
				bad(w, "yt-dlp Cookie 文件不存在："+p)
				return
			}
		}
		cfg.YtDlpCookies = p
	}
	if body.YtDlpJSRuntime != nil {
		p := strings.TrimSpace(*body.YtDlpJSRuntime)
		switch strings.ToLower(p) {
		case "", "auto", "off", "deno", "bun", "node":
		default:
			raw := p
			if i := strings.IndexByte(p, ':'); i > 0 && isRuntimeName(p[:i]) {
				raw = strings.TrimSpace(p[i+1:])
			}
			if st, err := os.Stat(raw); err != nil || st.IsDir() {
				bad(w, "JS runtime 路径不存在："+p)
				return
			}
		}
		cfg.YtDlpJSRuntime = p
	}
	if body.YtDlpImpersonate != nil {
		cfg.YtDlpImpersonate = strings.TrimSpace(*body.YtDlpImpersonate)
	}
	if body.YtDlpCookiesBrowser != nil {
		cfg.YtDlpCookiesFromBrowser = strings.TrimSpace(*body.YtDlpCookiesBrowser)
	}
	if body.YtDlpQuality != nil {
		q := strings.ToLower(strings.TrimSpace(*body.YtDlpQuality))
		if q == "" {
			q = "best"
		}
		if !source.ValidQuality(q) {
			badCode(w, "invalid_quality", "画质只支持 best/2160/1440/1080/720/480")
			return
		}
		cfg.YtDlpQuality = source.NormalizeQuality(q)
	}
	if body.YtDlpSubtitles != nil {
		cfg.YtDlpSubtitles = *body.YtDlpSubtitles
	}
	if body.YtDlpSubtitleLangs != nil {
		langs := ytdlp.SubtitleLangs(*body.YtDlpSubtitleLangs)
		if len(langs) == 0 {
			langs = []string{"zh", "en"}
		}
		cfg.YtDlpSubtitleLangs = strings.Join(langs, ",")
	}
	if body.YtDlpHandoff != nil {
		v := *body.YtDlpHandoff
		cfg.YtDlpHandoff = &v
		autosource.ConfigureHandoff(v)
	}
	if body.RetryCount != nil {
		if *body.RetryCount < 1 || *body.RetryCount > 8 {
			bad(w, "重试次数必须在 1–8 之间")
			return
		}
		cfg.RetryCount = *body.RetryCount
	}
	if body.RetryDelay != nil {
		if *body.RetryDelay < 1 || *body.RetryDelay > 30 {
			bad(w, "重试间隔必须在 1–30 秒之间")
			return
		}
		cfg.RetryDelay = *body.RetryDelay
	}
	if body.TorrentLimitKB != nil {
		if *body.TorrentLimitKB < 0 || *body.TorrentLimitKB > 102400 {
			bad(w, "磁力限速需在 0–102400 KB/s")
			return
		}
		cfg.TorrentLimitKB = *body.TorrentLimitKB
	}
	if body.HTTPLimitKB != nil {
		if *body.HTTPLimitKB < 0 || *body.HTTPLimitKB > 102400 {
			bad(w, "下载限速需在 0–102400 KB/s")
			return
		}
		cfg.HTTPLimitKB = *body.HTTPLimitKB
	}
	if body.HTTPConnections != nil {
		if *body.HTTPConnections < 1 || *body.HTTPConnections > 16 {
			bad(w, "单文件连接数需在 1–16 之间")
			return
		}
		cfg.HTTPConnections = *body.HTTPConnections
	}
	if body.PerSourceConcurrent != nil {
		if *body.PerSourceConcurrent < 1 || *body.PerSourceConcurrent > 8 {
			bad(w, "每来源并发需在 1–8 之间")
			return
		}
		cfg.PerSourceConcurrent = *body.PerSourceConcurrent
	}
	if body.PlayerVolume != nil {
		if *body.PlayerVolume < 0 || *body.PlayerVolume > 1 {
			bad(w, "音量需在 0–1 之间")
			return
		}
		cfg.PlayerVolume = *body.PlayerVolume
		cfg.PlayerVolumeSet = true
	}
	if body.PlayerMuted != nil {
		cfg.PlayerMuted = *body.PlayerMuted
		cfg.PlayerVolumeSet = true
	}
	if body.PlayerPlayMode != nil {
		mode := strings.ToLower(strings.TrimSpace(*body.PlayerPlayMode))
		switch mode {
		case "off", "one", "next", "all":
			cfg.PlayerPlayMode = mode
		default:
			bad(w, "播放模式只能是 off/one/next/all")
			return
		}
	}
	if body.CzkawkaPath != nil {
		cfg.CzkawkaPath = strings.TrimSpace(*body.CzkawkaPath)
	}
	if body.DedupeKeepPolicy != nil {
		v := strings.ToLower(strings.TrimSpace(*body.DedupeKeepPolicy))
		switch v {
		case "resolution", "largest", "smallest", "newest", "oldest", "rating", "shortest":
			cfg.DedupeKeepPolicy = v
		default:
			bad(w, "查重保留策略不合法")
			return
		}
	}
	if body.DedupeProtectedDirs != nil {
		dirs := *body.DedupeProtectedDirs
		if len(dirs) > 50 {
			dirs = dirs[:50]
		}
		cfg.DedupeProtectedDirs = cfg.DedupeProtectedDirs[:0]
		for _, d := range dirs {
			if d = strings.TrimSpace(d); d != "" {
				cfg.DedupeProtectedDirs = append(cfg.DedupeProtectedDirs, filepath.Clean(d))
			}
		}
	}
	if body.DedupeReferenceOnly != nil {
		cfg.DedupeReferenceOnly = *body.DedupeReferenceOnly
	}
	if body.TorrentBackend != nil {
		v := strings.ToLower(strings.TrimSpace(*body.TorrentBackend))
		if v != "builtin" && v != "qbittorrent" {
			bad(w, "磁力后端需为 builtin 或 qbittorrent")
			return
		}
		cfg.TorrentBackend = v
	}
	if body.QbtURL != nil {
		cfg.QbtURL = strings.TrimSpace(*body.QbtURL)
	}
	if body.QbtUser != nil {
		cfg.QbtUser = strings.TrimSpace(*body.QbtUser)
	}
	if body.QbtPass != nil {
		cfg.QbtPass = *body.QbtPass
	}
	if err := config.SaveSettings(s.paths, cfg); err != nil {
		bad(w, err.Error())
		return
	}
	s.mu.Lock()
	s.settings = cfg
	s.rev++
	s.mu.Unlock()
	proxyCfg := netproxy.NewConfig(cfg.ProxyMode, cfg.Proxy)
	if s.srcMgr != nil {
		s.srcMgr.SetProxy(proxyCfg)
	}
	websource.Configure(proxyCfg)
	if c := s.ytClient(); c != nil {
		c.SetPath(cfg.YtDlpPath)
		c.SetProxyConfig(proxyCfg)
		c.SetCookies(cfg.YtDlpCookies)
		c.SetJSRuntime(cfg.YtDlpJSRuntime)
		c.SetImpersonate(cfg.YtDlpImpersonate)
		c.SetCookiesFromBrowser(cfg.YtDlpCookiesFromBrowser)
	}
	s.applyDownloadSettings(cfg)
	s.logbuf.Add("config", fmt.Sprintf("代理模式=%s 代理=%s 并发=%d", cfg.ProxyMode, cfg.Proxy, cfg.Concurrent))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "proxy": cfg.Proxy, "proxyMode": cfg.ProxyMode, "concurrent": cfg.Concurrent,
	})
}

func isRuntimeName(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "deno", "bun", "node":
		return true
	}
	return false
}

func (s *Server) applyDownloadSettings(cfg config.Settings) {
	if s.dl == nil {
		return
	}
	s.dl.SetSettings(download.Settings{
		Concurrent:              cfg.Concurrent,
		FFmpeg:                  cfg.FFmpegPath,
		YtDlp:                   cfg.YtDlpPath,
		YtDlpCookies:            cfg.YtDlpCookies,
		YtDlpJSRuntime:          cfg.YtDlpJSRuntime,
		YtDlpImpersonate:        cfg.YtDlpImpersonate,
		YtDlpCookiesFromBrowser: cfg.YtDlpCookiesFromBrowser,
		YtDlpQuality:            cfg.YtDlpQuality,
		YtDlpSubtitles:          cfg.YtDlpSubtitles,
		YtDlpSubtitleLangs:      cfg.YtDlpSubtitleLangs,
		Proxy:                   netproxy.NewConfig(cfg.ProxyMode, cfg.Proxy),
		RetryCount:              cfg.RetryCount,
		RetryDelay:              time.Duration(cfg.RetryDelay) * time.Second,
		TorrentLimitKB:          cfg.TorrentLimitKB,
		HTTPLimitKB:             cfg.HTTPLimitKB,
		HTTPConnections:         cfg.HTTPConnections,
		PerSourceConcurrent:     cfg.PerSourceConcurrent,
		TorrentBackend:          cfg.TorrentBackend,
		QbtURL:                  cfg.QbtURL, QbtUser: cfg.QbtUser, QbtPass: cfg.QbtPass,
	})
}

func (s *Server) handleClientLog(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Level   string `json:"level"`
		Message string `json:"message"`
		URL     string `json:"url"`
		Ms      any    `json:"ms"`
		Stack   string `json:"stack"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	requestID := w.Header().Get("X-Request-Id")
	s.logbuf.AddEntry(LogEntry{
		Level: body.Level, Kind: "client", Message: body.Message, RequestID: requestID,
		Fields: map[string]any{"url": body.URL, "ms": body.Ms, "stack": body.Stack},
	})
	s.metrics.recordClientError(body.Level, body.Message, body.URL, requestID)
	rec := map[string]any{
		"t":     time.Now().Format("2006-01-02 15:04:05.000"),
		"level": body.Level,
		"msg":   body.Message,
		"url":   body.URL,
		"ms":    body.Ms,
		"stack": body.Stack,
	}
	b, _ := json.Marshal(rec)
	if err := os.MkdirAll(s.paths.Logs, 0o755); err == nil {
		p := filepath.Join(s.paths.Logs, "client.log")
		if info, err := os.Stat(p); err == nil && info.Size() > 1<<20 {
			_ = os.Rename(p, p+".1")
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = f.Write(append(b, '\n'))
			_ = f.Close()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRevealContent(w http.ResponseWriter, r *http.Request) {
	if err := openPath(s.paths.Content); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": s.paths.Content})
}
