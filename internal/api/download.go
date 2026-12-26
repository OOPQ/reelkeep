package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/download"
	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/source"
)

// downloadInfo 返回下载队列快照；下载器未启用时给一个空壳。
func (s *Server) downloadInfo() download.Info {
	if s.dl == nil {
		return download.Info{
			Phase: "idle", Active: []string{}, Errors: []map[string]string{},
			Items: []download.Item{},
		}
	}
	return s.dl.Info()
}

// ReloadRow 在下载完成后把台账行从数据库刷回内存。
func (s *Server) ReloadRow(token string) {
	row, ok, err := s.st.GetRow(token)
	if err != nil || !ok {
		return
	}
	s.mu.Lock()
	for i := range s.rows {
		if s.rows[i].Token == token {
			s.rows[i] = row
			break
		}
	}
	if row.Status == "done" && row.FilePath != "" {
		s.index.AddFile(row.FilePath)
	}
	s.rev++
	s.rowsRev++
	s.mu.Unlock()
	if row.UID != "" {
		s.uids.Store(row.Token, row.UID)
	}
	if row.Status == "done" && row.FilePath != "" {
		s.invalidateStorageOverview()
		s.EnqueuePreview(s.coverUID(row))
		if strings.TrimSpace(row.Seconds) == "" || strings.TrimSpace(row.Res) == "" || strings.TrimSpace(row.Duration) == "" {
			go s.fillMediaInfos([]string{row.Token})
		}
	}
}

// handleDownloadAdd 把选中条目加入下载队列。
func (s *Server) handleDownloadAdd(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	if s.dl == nil {
		bad(w, "下载器未启用")
		return
	}
	var body struct {
		Tokens  []string `json:"tokens"`
		Status  string   `json:"status"`
		Files   []int    `json:"files"`
		Quality string   `json:"quality"`
		Engine  string   `json:"engine"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	if len(body.Tokens) > 200 {
		bad(w, "一次最多加入 200 条")
		return
	}
	quality := strings.ToLower(strings.TrimSpace(body.Quality))
	if quality != "" && !source.ValidQuality(quality) {
		badCode(w, errInvalidQuality, "画质只支持 best/2160/1440/1080/720/480")
		return
	}
	rawEngine := strings.ToLower(strings.TrimSpace(body.Engine))
	engine := source.NormalizeEngine(rawEngine)
	if rawEngine != "" && rawEngine != "auto" && engine == "" {
		badCode(w, errInvalidEngine, "下载引擎只支持 auto/native/ytdlp")
		return
	}

	res := s.enqueueDownloadTokens(body.Tokens, engine, quality, body.Files)
	if res.AuthRequired {
		badCode(w, errSourceAuth, "该源需要登录 Cookie，yt-dlp 引擎不会注入源凭据；请使用内置下载器")
		return
	}
	s.logbuf.Add("download", "加入下载队列 "+strconv.Itoa(res.Started)+" 条")
	s.Bump(false)
	if res.Started == 0 {
		msg := "没有可加入队列的条目（可能已有文件或不在台账里）"
		if len(res.Errors) > 0 {
			msg = strings.Join(res.Errors, "; ")
		}
		bad(w, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "started": res.Started, "skipped": res.Skipped, "errors": res.Errors,
	})
}

type enqueueResult struct {
	Started      int
	Skipped      int
	Errors       []string
	AuthRequired bool
}

// enqueueDownloadTokens 是下载入队的唯一内部入口；HTTP handler、采集箱和榜单直接入库共用。
func (s *Server) enqueueDownloadTokens(tokens []string, engine, quality string, files []int) enqueueResult {
	var res enqueueResult
	if s.dl == nil {
		res.Errors = append(res.Errors, "下载器未启用")
		return res
	}
	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	idx := s.index
	s.mu.RUnlock()

	for _, tk := range tokens {
		tk = s.st.ResolveToken(tk)
		row, ok := findRow(rows, tk)
		if !ok {
			res.Skipped++
			continue
		}
		if row.Status == "recycled" {
			res.Skipped++
			continue
		}
		if row.URL == "" {
			res.Errors = append(res.Errors, tk+": 没有播放地址")
			continue
		}
		if file, ok := resolveFileIn(rows, idx, s.paths.Content, tk); ok && file != "" {
			res.Skipped++
			continue
		}
		spec, rerr := s.reg.ResolveDownload(context.Background(), row)
		if rerr != nil {
			res.Errors = append(res.Errors, tk+": "+rerr.Error())
			continue
		}
		row.URL = spec.URL
		mode := spec.Mode
		if mode == "" {
			mode = "http"
		}
		headers := row.DownloadHeaders
		if b, err := json.Marshal(spec.Headers); err == nil {
			headers = string(b)
		}
		taskEngine := row.Engine
		switch engine {
		case source.EngineYTDLP:
			if m, ok := s.reg.Manifest(row.Source); ok && m.AuthType != "" {
				res.AuthRequired = true
				return res
			}
			page := strings.TrimSpace(row.PageURL)
			if page == "" {
				page = strings.TrimSpace(row.URL)
			}
			if page == "" {
				res.Errors = append(res.Errors, tk+": 没有页面地址，无法交给 yt-dlp")
				continue
			}
			row.URL = page
			mode = source.ModeYTDLP
			taskEngine = source.EngineYTDLP
			headers = ""
		case source.EngineNative:
			if spec.Engine == source.EngineYTDLP {
				res.Errors = append(res.Errors, tk+": 这个条目需要 yt-dlp 引擎（音视频合并/站点解析）")
				continue
			}
		}
		task := model.DownloadTask{
			Token: row.Token, UID: row.UID, Source: row.Source, SourceID: row.SourceID,
			Engine: taskEngine, Origin: row.Origin,
			URL: row.URL, Mode: mode, Quality: quality, Headers: headers,
			UseAuth: spec.UseAuth, RefreshOn410: spec.RefreshOn410,
			State: "queued", AddedAt: time.Now().Format("2006-01-02 15:04:05"),
		}
		if len(tokens) == 1 && len(files) > 0 {
			task.Files = files
		}
		added, err := s.dl.Enqueue(task)
		if err != nil {
			res.Errors = append(res.Errors, tk+": "+err.Error())
			continue
		}
		if added {
			res.Started++
		} else {
			res.Skipped++
		}
	}
	return res
}

func (s *Server) handleDownloadPause(w http.ResponseWriter, r *http.Request) {
	if s.dl == nil {
		bad(w, "下载器未启用")
		return
	}
	var body struct {
		On     bool     `json:"on"`
		Tokens []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	n := s.dl.Pause(body.On, body.Tokens)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": n})
}

func (s *Server) handleDownloadCancel(w http.ResponseWriter, r *http.Request) {
	if s.dl == nil {
		bad(w, "下载器未启用")
		return
	}
	var body struct {
		Tokens []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	n := s.dl.Cancel(body.Tokens)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": n})
}

func (s *Server) handleDownloadClearDone(w http.ResponseWriter, r *http.Request) {
	if s.dl == nil {
		bad(w, "下载器未启用")
		return
	}
	n := s.dl.ClearDone()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": n})
}

// handleDownloadClearFailed 清理失败队列记录。
func (s *Server) handleDownloadClearFailed(w http.ResponseWriter, r *http.Request) {
	if s.dl == nil {
		bad(w, "下载器未启用")
		return
	}
	n := s.dl.ClearFailed()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": n})
}

func (s *Server) handleDownloadReset(w http.ResponseWriter, r *http.Request) {
	if s.dl == nil {
		bad(w, "下载器未启用")
		return
	}
	n := s.dl.Reset()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "killed": n, "reverted": 0})
}

func (s *Server) handleDownloadRepair(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	renamed, deleted, skipped := 0, 0, 0
	probe := s.ffprobePath()
	ffmpeg := s.ffmpegPath()
	validator := ""
	switch {
	case probe != "":
		validator = "ffprobe"
	case ffmpeg != "":
		validator = "ffmpeg"
	}

	_ = filepath.WalkDir(s.paths.Content, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			// 下载工作区的 .part 由下载器管理，不能在这里直接改名成成品。
			if path != s.paths.Content && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if medialayout.IsWorkPath(s.paths.Content, path) {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(path), ".mp4.part") {
			return nil
		}
		final := strings.TrimSuffix(path, ".part")
		if st, err := os.Stat(final); err == nil {
			// 已有正片：.part 比正片小就删掉，避免重复
			if pst, err := os.Stat(path); err == nil && st.Size() >= pst.Size() {
				if os.Remove(path) == nil {
					deleted++
				}
			} else {
				skipped++
			}
			return nil
		}
		if validator == "" {
			skipped++
			return nil
		}
		ok := false
		if probe != "" {
			ok = validPartProbe(probe, path)
		} else {
			ok = validPartFrame(ffmpeg, path)
		}
		if !ok {
			skipped++
			return nil
		}
		if err := os.Rename(path, final); err != nil {
			skipped++
		} else {
			renamed++
		}
		return nil
	})

	note := ""
	if validator == "" {
		note = "未找到 ffprobe/ffmpeg，未校验 .part"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "renamed": renamed, "deleted": deleted, "skipped": skipped,
		"validator": validator, "note": note,
	})
}

// ffprobePath 优先找 ffmpeg 同目录的 ffprobe，其次 PATH。
func (s *Server) ffprobePath() string {
	s.cfgMu.Lock()
	raw := strings.TrimSpace(s.settings.FFmpegPath)
	s.cfgMu.Unlock()
	ff := proc.FindFFmpeg(raw)
	names := []string{"ffprobe", "ffprobe.exe"}
	if ff != "" {
		dir := filepath.Dir(ff)
		for _, n := range names {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

// validPartProbe 用 ffprobe 读时长，能读出正数才认为文件完整。
func validPartProbe(probe, path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, probe,
		"-v", "error", "-show_entries", "format=duration",
		"-of", "default=nw=1:nk=1", path)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return err == nil && d > 0
}

// validPartFrame 没有 ffprobe 时的兜底：让 ffmpeg 解一帧视频，成功即说明容器可读。
func validPartFrame(ffmpeg, path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-v", "error", "-i", path, "-map", "0:v:0", "-frames:v", "1", "-f", "null", "-")
	proc.HideWindow(cmd)
	return cmd.Run() == nil
}
