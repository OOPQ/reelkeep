package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

const (
	toolYtDlp   = "yt-dlp"
	toolFFmpeg  = "ffmpeg"
	toolFFprobe = "ffprobe"
)

type toolProgress struct {
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Stage string `json:"stage"`
}

type toolStatus struct {
	ID              string       `json:"id"`
	Label           string       `json:"label"`
	Installed       bool         `json:"installed"`
	Path            string       `json:"path"`
	Version         string       `json:"version"`
	Source          string       `json:"source"`
	Channel         string       `json:"channel,omitempty"`
	Latest          string       `json:"latest,omitempty"`
	UpdateAvailable bool         `json:"updateAvailable"`
	Busy            bool         `json:"busy"`
	Progress        toolProgress `json:"progress"`
	Error           string       `json:"error,omitempty"`
}

type toolJob struct {
	Running    bool     `json:"running"`
	Tools      []string `json:"tools"`
	Done       int64    `json:"done"`
	Total      int64    `json:"total"`
	Stage      string   `json:"stage"`
	Error      string   `json:"error,omitempty"`
	StartedAt  string   `json:"startedAt,omitempty"`
	FinishedAt string   `json:"finishedAt,omitempty"`
}

type toolState struct {
	mu            sync.Mutex
	statuses      map[string]*toolStatus
	checkedAt     time.Time
	job           toolJob
	cancel        context.CancelFunc
	latestAt      time.Time
	latest        string
	latestChannel string
	checking      bool
	initialized   bool
}

func newToolState() *toolState {
	return &toolState{statuses: map[string]*toolStatus{
		toolYtDlp:   {ID: toolYtDlp, Label: "yt-dlp"},
		toolFFmpeg:  {ID: toolFFmpeg, Label: "FFmpeg"},
		toolFFprobe: {ID: toolFFprobe, Label: "ffprobe"},
	}}
}

func toolSource(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(path), strings.ToLower(proc.ToolBinDir())) {
		return "user"
	}
	return "path"
}

func (s *Server) refreshToolStatus(ctx context.Context) {
	if s.tools == nil {
		return
	}
	s.tools.mu.Lock()
	if time.Since(s.tools.checkedAt) < 2*time.Minute {
		s.tools.mu.Unlock()
		return
	}
	s.tools.mu.Unlock()

	s.mu.RLock()
	cfg := s.settings
	c := s.ytdlp
	s.mu.RUnlock()

	ffmpegPath := proc.FindFFmpeg(cfg.FFmpegPath)
	ffprobePath := proc.FindFFprobe(ffmpegPath)
	ytPath := ""
	if c != nil {
		ytPath = c.Path()
	}
	if ytPath == "" {
		ytPath = ytdlp.Find(cfg.YtDlpPath)
	}

	ffmpegVersion, ffmpegErr := "", ""
	if ffmpegPath != "" {
		vctx, cancel := context.WithTimeout(ctx, 6*time.Second)
		if v, err := proc.Version(vctx, ffmpegPath); err == nil {
			ffmpegVersion = v
		} else {
			ffmpegErr = err.Error()
		}
		cancel()
	}
	ffprobeVersion, ffprobeErr := "", ""
	if ffprobePath != "" {
		vctx, cancel := context.WithTimeout(ctx, 6*time.Second)
		if v, err := proc.Version(vctx, ffprobePath); err == nil {
			ffprobeVersion = v
		} else {
			ffprobeErr = err.Error()
		}
		cancel()
	}
	ytVersion, ytErr := "", ""
	if c != nil && c.Available() {
		vctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		if v, err := c.Version(vctx); err == nil {
			ytVersion = v
		} else {
			ytErr = err.Error()
			v2ctx, v2cancel := context.WithTimeout(ctx, 8*time.Second)
			if v2, err2 := ytdlp.VersionAt(v2ctx, ytPath); err2 == nil {
				ytVersion = v2
				ytErr = ""
			}
			v2cancel()
		}
		cancel()
	} else if ytPath != "" {
		// A path can exist while the injected client is unavailable in tests.
		ytErr = ytdlp.ErrNotInstalled.Error()
	}

	s.tools.mu.Lock()
	s.tools.checkedAt = time.Now()
	set := func(id, label, path, version, errText string) {
		st := s.tools.statuses[id]
		if st == nil {
			st = &toolStatus{ID: id, Label: label}
			s.tools.statuses[id] = st
		}
		st.Label = label
		st.Path = path
		st.Installed = path != ""
		st.Version = version
		st.Source = toolSource(path)
		st.Error = errText
		st.Progress = toolProgress{}
	}
	set(toolFFmpeg, "FFmpeg", ffmpegPath, ffmpegVersion, ffmpegErr)
	set(toolFFprobe, "ffprobe", ffprobePath, ffprobeVersion, ffprobeErr)
	set(toolYtDlp, "yt-dlp", ytPath, ytVersion, ytErr)
	ytChannel := toolChannel(ytVersion)
	if st := s.tools.statuses[toolYtDlp]; st != nil {
		st.Channel = ytChannel
	}
	if s.tools.latest != "" {
		st := s.tools.statuses[toolYtDlp]
		st.Latest = s.tools.latest
		st.UpdateAvailable = st.Installed && st.Version != "" && !sameToolVersion(st.Version, st.Latest)
	}
	if st := s.tools.statuses[toolYtDlp]; st.Installed && st.Version == "" {
		// Some PyInstaller builds fail to report --version in a restricted
		// launcher, but still work for parsing. Do not show a scary error for
		// an otherwise present executable.
		st.Error = ""
	}
	if st := s.tools.statuses[toolFFmpeg]; st.Installed {
		st.UpdateAvailable = !s.tools.statuses[toolFFprobe].Installed
	}
	if s.tools.job.Running {
		for _, id := range s.tools.job.Tools {
			if st := s.tools.statuses[id]; st != nil {
				st.Busy = true
				st.Progress = toolProgress{Done: s.tools.job.Done, Total: s.tools.job.Total, Stage: s.tools.job.Stage}
			}
		}
	}
	stale := time.Since(s.tools.latestAt) > 6*time.Hour || s.tools.latestChannel != defaultYtdlpChannel
	checking := s.tools.checking
	s.tools.mu.Unlock()

	if stale && !checking {
		go s.checkYtDlpLatest()
	}
}

const (
	defaultYtdlpChannel = "nightly"
)

func sameToolVersion(a, b string) bool {
	a = strings.TrimPrefix(strings.TrimSpace(a), "v")
	b = strings.TrimPrefix(strings.TrimSpace(b), "v")
	return a != "" && a == b
}

// toolChannel 从 yt-dlp 版本号判断更新通道。nightly 版本通常比 stable
// 多一段构建时间（2026.11.24.232653），stable 只有日期（2026.11.23）。
func toolChannel(version string) string {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if strings.Count(v, ".") >= 3 {
		return "nightly"
	}
	return "stable"
}

func (s *Server) checkYtDlpLatest() {
	if s.tools == nil {
		return
	}
	s.tools.mu.Lock()
	if s.tools.checking {
		s.tools.mu.Unlock()
		return
	}
	s.tools.checking = true
	s.tools.mu.Unlock()

	s.mu.RLock()
	proxy := netproxy.NewConfig(s.settings.ProxyMode, s.settings.Proxy).Effective().URLString()
	s.mu.RUnlock()
	channel := defaultYtdlpChannel
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	latest, err := ytdlp.LatestVersionChannel(ctx, proxy, channel)

	s.tools.mu.Lock()
	defer s.tools.mu.Unlock()
	s.tools.checking = false
	s.tools.latestAt = time.Now()
	if err != nil || latest == "" {
		return
	}
	s.tools.latest = latest
	s.tools.latestChannel = channel
	if st := s.tools.statuses[toolYtDlp]; st != nil {
		st.Channel = channel
		st.Latest = latest
		st.UpdateAvailable = st.Installed && st.Version != "" && !sameToolVersion(st.Version, latest)
	}
}

func (s *Server) handleToolPick(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tool string `json:"tool"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	s.mu.RLock()
	picker := s.filePicker
	s.mu.RUnlock()
	if picker == nil {
		bad(w, "当前不是桌面窗口，请手动填写路径")
		return
	}
	path, err := picker()
	if err != nil || strings.TrimSpace(path) == "" {
		bad(w, "已取消")
		return
	}
	switch body.Tool {
	case "yt-dlp":
		err = s.setYtDlpPath(path)
	case "ffmpeg":
		err = s.setFFmpegPath(path)
	default:
		bad(w, "未知工具")
		return
	}
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path})
}

func (s *Server) handleToolsStatus(w http.ResponseWriter, r *http.Request) {
	if s.tools == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tools": map[string]any{}, "job": toolJob{}})
		return
	}
	s.refreshToolStatus(r.Context())
	s.tools.mu.Lock()
	toolsOut := make(map[string]toolStatus, len(s.tools.statuses))
	for id, st := range s.tools.statuses {
		cp := *st
		if s.tools.job.Running {
			for _, active := range s.tools.job.Tools {
				if active == id {
					cp.Busy = true
					pct := float64(0)
					if s.tools.job.Total > 0 {
						pct = float64(s.tools.job.Done) / float64(s.tools.job.Total)
					}
					cp.Progress = toolProgress{
						Done: int64(pct * 100), Total: 100,
						Stage: s.tools.job.Stage,
					}
				}
			}
		}
		toolsOut[id] = cp
	}
	job := s.tools.job
	s.tools.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tools": toolsOut, "job": job})
}

func (s *Server) handleToolsInstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tools   []string `json:"tools"`
		Force   bool     `json:"force"`
		Channel string   `json:"channel"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if s.tools == nil {
		bad(w, "工具管理器未初始化")
		return
	}
	s.refreshToolStatus(r.Context())
	s.tools.mu.Lock()
	if body.Channel == "" {
		body.Channel = defaultYtdlpChannel
	}
	if s.tools.job.Running {
		s.tools.mu.Unlock()
		bad(w, "工具正在安装或更新，请稍候")
		return
	}
	var ids []string
	seen := map[string]bool{}
	for _, id := range body.Tools {
		id = strings.TrimSpace(id)
		switch id {
		case toolYtDlp, toolFFmpeg, toolFFprobe:
		default:
			continue
		}
		if id == toolFFprobe {
			id = toolFFmpeg
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		for _, id := range []string{toolYtDlp, toolFFmpeg} {
			st := s.tools.statuses[id]
			if st == nil || !st.Installed || (body.Force && id != toolFFmpeg) || st.UpdateAvailable {
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	if len(ids) > 0 && !body.Force {
		filtered := make([]string, 0, len(ids))
		for _, id := range ids {
			st := s.tools.statuses[id]
			if st != nil && st.Installed && !st.UpdateAvailable {
				continue
			}
			filtered = append(filtered, id)
		}
		ids = filtered
	}
	if len(ids) == 0 {
		s.tools.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "already": true, "tools": []string{}})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.tools.job = toolJob{
		Running: true, Tools: ids, Total: int64(len(ids) * 100),
		Stage: "准备安装", StartedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	s.tools.cancel = cancel
	for _, id := range ids {
		if st := s.tools.statuses[id]; st != nil {
			st.Busy = true
			st.Error = ""
		}
	}
	s.tools.mu.Unlock()

	go s.runToolsInstall(ctx, ids, body.Force, body.Channel)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "started": true, "tools": ids})
}

func (s *Server) handleToolsCancel(w http.ResponseWriter, r *http.Request) {
	if s.tools == nil {
		bad(w, "工具管理器未初始化")
		return
	}
	s.tools.mu.Lock()
	if !s.tools.job.Running || s.tools.cancel == nil {
		s.tools.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	s.tools.job.Stage = "正在取消"
	s.tools.cancel()
	s.tools.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) runToolsInstall(ctx context.Context, ids []string, force bool, channel string) {
	s.mu.RLock()
	proxy := netproxy.NewConfig(s.settings.ProxyMode, s.settings.Proxy).Effective().URLString()
	s.mu.RUnlock()
	var firstErr error
	for i, id := range ids {
		if ctx.Err() != nil {
			firstErr = ctx.Err()
			break
		}
		base := int64(i * 100)
		s.setToolJobProgress(base, int64(len(ids)*100), "准备 "+id)
		var err error
		switch id {
		case toolYtDlp:
			var path string
			path, err = ytdlp.InstallChannelWithProgress(ctx, proxy, channel, func(done, total int64, _ string) {
				pct := int64(0)
				if total > 0 {
					pct = done * 100 / total
				}
				s.setToolJobProgress(base+pct, int64(len(ids)*100), "下载 yt-dlp")
			})
			if err == nil {
				err = s.setYtDlpPath(path)
			}
		case toolFFmpeg:
			var path string
			path, err = proc.InstallFFmpegWithProgress(ctx, proxy, func(done, total int64, stage string) {
				pct := int64(0)
				if total > 0 {
					pct = done * 100 / total
				}
				s.setToolJobProgress(base+pct, int64(len(ids)*100), "下载 "+stage)
			})
			if err == nil {
				err = s.setFFmpegPath(path)
			}
		}
		if err != nil {
			firstErr = err
			break
		}
	}
	s.tools.mu.Lock()
	s.tools.job.Running = false
	s.tools.cancel = nil
	s.tools.job.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	if firstErr != nil {
		s.tools.job.Error = firstErr.Error()
		s.tools.job.Stage = "安装失败"
	} else {
		s.tools.job.Done = s.tools.job.Total
		s.tools.job.Stage = "安装完成"
	}
	for _, id := range ids {
		if st := s.tools.statuses[id]; st != nil {
			st.Busy = false
		}
	}
	s.tools.checkedAt = time.Time{}
	s.tools.mu.Unlock()
	if firstErr != nil {
		s.logbuf.Add("tools", "工具安装失败: "+firstErr.Error())
	} else {
		s.logbuf.Add("tools", "工具安装完成: "+strings.Join(ids, ", "))
	}
	s.mu.Lock()
	s.rev++
	s.mu.Unlock()
}

func (s *Server) setToolJobProgress(done, total int64, stage string) {
	if s.tools == nil {
		return
	}
	s.tools.mu.Lock()
	s.tools.job.Done = done
	s.tools.job.Total = total
	s.tools.job.Stage = stage
	s.tools.mu.Unlock()
}

func (s *Server) setYtDlpPath(path string) error {
	path = strings.TrimSpace(path)
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.mu.Lock()
	cfg := s.settings
	cfg.YtDlpPath = path
	s.settings = cfg
	c := s.ytdlp
	s.mu.Unlock()
	if err := config.SaveSettings(s.paths, cfg); err != nil {
		return err
	}
	if c != nil {
		c.SetPath(path)
	}
	s.applyDownloadSettings(cfg)
	return nil
}

func (s *Server) setFFmpegPath(path string) error {
	path = strings.TrimSpace(path)
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.mu.Lock()
	cfg := s.settings
	cfg.FFmpegPath = path
	s.settings = cfg
	s.mu.Unlock()
	if err := config.SaveSettings(s.paths, cfg); err != nil {
		return err
	}
	s.applyDownloadSettings(cfg)
	return nil
}
