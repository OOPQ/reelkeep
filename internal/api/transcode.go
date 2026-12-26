package api

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/migrate"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/store"
)

type transcodePreset struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
}

var transcodePresets = []transcodePreset{
	{ID: "remux", Label: "仅重封装 MP4", Desc: "不重新编码，速度最快；只改变容器/faststart"},
	{ID: "standard1080", Label: "标准 1080p H.264", Desc: "质量与兼容性平衡，适合大多数视频"},
	{ID: "compact720", Label: "省空间 720p H.264", Desc: "明显缩小，兼容性最好"},
	{ID: "hevc720", Label: "高压缩 720p H.265", Desc: "更小，但部分旧设备不支持"},
}

type transcodeJob struct {
	Running    bool     `json:"running"`
	Tokens     []string `json:"tokens"`
	Done       int      `json:"done"`
	Total      int      `json:"total"`
	Current    string   `json:"current"`
	Preset     string   `json:"preset"`
	Progress   float64  `json:"progress"`
	Speed      string   `json:"speed"`
	State      string   `json:"state"`
	Error      string   `json:"error"`
	Outputs    []string `json:"outputs"`
	StartedAt  string   `json:"startedAt"`
	FinishedAt string   `json:"finishedAt"`
	JobIDs     []string `json:"-"`
}

func (s *Server) handleTranscodePresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "presets": transcodePresets})
}

func (s *Server) handleTranscodeStatus(w http.ResponseWriter, r *http.Request) {
	s.transcodeMu.Lock()
	job := transcodeJob{}
	if s.transcode != nil {
		job = *s.transcode
	}
	s.transcodeMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job})
}

func (s *Server) handleTranscodeStart(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	var body struct {
		Tokens  []string `json:"tokens"`
		Preset  string   `json:"preset"`
		Replace *bool    `json:"replace"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.Tokens) == 0 {
		bad(w, "请选择要压缩的视频")
		return
	}
	if len(body.Tokens) > 100 {
		bad(w, "单次最多 100 条")
		return
	}
	progress := transcodePreset{}
	for _, p := range transcodePresets {
		if p.ID == body.Preset {
			progress = p
		}
	}
	if progress.ID == "" {
		bad(w, "未知预设")
		return
	}
	replace := true
	if body.Replace != nil {
		replace = *body.Replace
	}
	s.transcodeMu.Lock()
	if s.transcode != nil && s.transcode.Running {
		s.transcodeMu.Unlock()
		conflict(w, errTaskRunning, "已有压缩任务正在进行")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.transcodeCancel = cancel
	var started []string
	type skippedJob struct {
		Token  string `json:"token"`
		Reason string `json:"reason"`
	}
	var skipped []skippedJob
	for _, token := range body.Tokens {
		if _, ok, _ := s.st.ActiveMediaJobForToken(token); ok {
			skipped = append(skipped, skippedJob{Token: token, Reason: "已有压缩任务"})
			continue
		}
		started = append(started, token)
	}
	if len(started) == 0 {
		s.transcodeCancel = nil
		s.transcodeMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "started": []string{}, "skipped": skipped})
		return
	}
	s.transcode = &transcodeJob{
		Running: true, Tokens: started, Total: len(started), Preset: progress.ID,
		State: "queued", StartedAt: time.Now().Format("2006-01-02 15:04:05"), Outputs: []string{},
	}
	job := s.transcode
	for i, token := range started {
		id := fmt.Sprintf("tc-%d-%d", time.Now().UnixNano(), i)
		job.JobIDs = append(job.JobIDs, id)
		_ = s.st.SaveMediaJob(store.MediaJob{
			ID: id, Kind: "transcode", Token: token, State: "queued", Preset: progress.ID,
			CreatedAt: time.Now().Format("2006-01-02 15:04:05"),
		})
	}
	s.transcodeMu.Unlock()
	go s.runTranscode(ctx, job, progress.ID, replace)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": job, "started": started, "skipped": skipped})
}

func (s *Server) handleTranscodeCancel(w http.ResponseWriter, r *http.Request) {
	s.transcodeMu.Lock()
	if s.transcodeCancel != nil {
		s.transcodeCancel()
	}
	if s.transcode != nil {
		s.transcode.State = "cancelling"
	}
	s.transcodeMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) runTranscode(ctx context.Context, job *transcodeJob, preset string, replace bool) {
	ff := s.ffmpegPath()
	if ff == "" {
		s.finishTranscode(job, "failed", "未配置 ffmpeg")
		return
	}
	_ = os.MkdirAll(filepath.Join(s.paths.Root, "cache", "transcode-backups"), 0o755)
	_ = os.MkdirAll(s.paths.Exports, 0o755)
	for i, token := range job.Tokens {
		if ctx.Err() != nil {
			s.finishTranscode(job, "cancelled", "")
			return
		}
		row, ok, err := s.st.GetRow(token)
		if err != nil || !ok || row.FilePath == "" || row.Status != "done" {
			s.setTranscodeError(job, "跳过 "+token+"：没有本地完成文件")
			if i < len(job.JobIDs) {
				if mj, ok, _ := s.st.MediaJob(job.JobIDs[i]); ok {
					mj.State, mj.Error = "failed", "没有本地完成文件"
					_ = s.st.UpdateMediaJob(mj)
				}
			}
			continue
		}
		s.setTranscodeCurrent(job, token)
		var mj store.MediaJob
		if i < len(job.JobIDs) {
			mj, _, _ = s.st.MediaJob(job.JobIDs[i])
		}
		out, err := s.transcodeOne(ctx, job, ff, row, preset, replace, &mj)
		if err != nil {
			mj.State, mj.Error = "failed", err.Error()
			mj.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
			_ = s.st.UpdateMediaJob(mj)
			s.setTranscodeError(job, token+": "+err.Error())
			continue
		}
		s.transcodeMu.Lock()
		job.Done++
		job.Outputs = append(job.Outputs, out)
		job.Progress = 100
		job.Speed = ""
		s.transcodeMu.Unlock()
	}
	if ctx.Err() != nil {
		s.finishTranscode(job, "cancelled", "")
		return
	}
	s.finishTranscode(job, "done", "")
}

func (s *Server) transcodeOne(ctx context.Context, job *transcodeJob, ff string, row model.Row, preset string, replace bool, mj *store.MediaJob) (string, error) {
	input := row.FilePath
	duration := probeDuration(ff, input, row.Seconds)
	if duration <= 0 {
		return "", fmt.Errorf("无法读取视频时长")
	}
	stagingDir := filepath.Join(s.paths.Root, "cache", "transcode-staging")
	_ = os.MkdirAll(stagingDir, 0o755)
	tmp := filepath.Join(stagingDir, mj.ID+".part.mp4")
	_ = os.Remove(tmp)
	if mj.ID == "" {
		mj.ID = fmt.Sprintf("tc-%d", time.Now().UnixNano())
	}
	mj.State = "running"
	mj.InputPath = input
	mj.StagingPath = tmp
	if st, err := os.Stat(input); err == nil {
		mj.OldSize = st.Size()
		mj.OldMtime = st.ModTime().Format("2006-01-02 15:04:05")
	}
	mj.StartedAt = time.Now().Format("2006-01-02 15:04:05")
	_ = s.st.SaveMediaJob(*mj)
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", input,
		"-map", "0:v:0?", "-map", "0:a:0?", "-progress", "pipe:1", "-nostats"}
	switch preset {
	case "remux":
		args = append(args, "-c", "copy", "-movflags", "+faststart")
	case "standard1080":
		args = append(args, "-vf", "scale=-2:1080:flags=lanczos", "-c:v", "libx264", "-preset", "veryfast",
			"-crf", "23", "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart")
	case "hevc720":
		args = append(args, "-vf", "scale=-2:720:flags=lanczos", "-c:v", "libx265", "-preset", "veryfast",
			"-crf", "28", "-tag:v", "hvc1", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart")
	default:
		args = append(args, "-vf", "scale=-2:720:flags=lanczos", "-c:v", "libx264", "-preset", "veryfast",
			"-crf", "26", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart")
	}
	args = append(args, "-f", "mp4", tmp)
	cmd := exec.CommandContext(ctx, ff, args...)
	proc.HideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return "", err
	}
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case strings.HasPrefix(line, "out_time_ms="):
			v, _ := strconv.ParseFloat(strings.TrimPrefix(line, "out_time_ms="), 64)
			if duration > 0 {
				p := v / (duration * 1_000_000) * 100
				if p > 99.5 {
					p = 99.5
				}
				s.transcodeMu.Lock()
				job.Progress = p
				s.transcodeMu.Unlock()
			}
		case strings.HasPrefix(line, "speed="):
			s.transcodeMu.Lock()
			job.Speed = strings.TrimPrefix(line, "speed=")
			s.transcodeMu.Unlock()
		}
	}
	if err := cmd.Wait(); err != nil {
		_ = os.Remove(tmp)
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 400 {
			msg = msg[len(msg)-400:]
		}
		return "", fmt.Errorf("%s", msg)
	}
	if st, err := os.Stat(tmp); err != nil || st.Size() <= 1024 {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("压缩输出为空")
	}
	if err := validateVideo(ff, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("压缩结果校验失败: %w", err)
	}
	mj.State = "validating"
	mj.Progress = 99
	_ = s.st.UpdateMediaJob(*mj)
	if !replace {
		name := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input)) + "-compressed.mp4"
		out := filepath.Join(s.paths.Exports, name)
		if err := os.Rename(tmp, out); err != nil {
			return "", err
		}
		mj.State = "done"
		mj.OutputPath = out
		mj.StagingPath = ""
		mj.NewSize = 0
		mj.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		if st, err := os.Stat(out); err == nil {
			mj.NewSize = st.Size()
			mj.NewMtime = st.ModTime().Format("2006-01-02 15:04:05")
		}
		_ = s.st.UpdateMediaJob(*mj)
		return out, nil
	}
	backupDir := filepath.Join(s.paths.Root, "cache", "transcode-backups")
	target := input
	if !strings.EqualFold(filepath.Ext(input), ".mp4") {
		target = strings.TrimSuffix(input, filepath.Ext(input)) + ".mp4"
	}
	backup := filepath.Join(backupDir, mj.ID+"-"+s.coverUID(row)+filepath.Ext(input))
	mj.State = "swapping"
	mj.BackupPath = backup
	mj.OutputPath = target
	mj.SwappedAt = time.Now().Format("2006-01-02 15:04:05")
	_ = s.st.SaveMediaJob(*mj)
	if err := os.Rename(input, backup); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("备份原文件失败: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Rename(backup, input)
		_ = os.Remove(tmp)
		return "", fmt.Errorf("替换原文件失败: %w", err)
	}
	st, _ := os.Stat(target)
	row.FileName = filepath.Base(target)
	row.FilePath = target
	row.FileSize = strconv.FormatInt(st.Size(), 10)
	row.FileDate = st.ModTime().Format("2006-01-02 15:04:05")
	if w, h, secs := probeVideoMeta(ff, target); w > 0 && h > 0 {
		row.Res = fmt.Sprintf("%dx%d", w, h)
		if secs > 0 {
			row.Seconds = strconv.FormatFloat(secs, 'f', 2, 64)
			row.Duration = formatClock(secs)
		}
	}
	if err := s.st.UpsertRows([]model.Row{row}); err != nil {
		_ = os.Rename(backup, input)
		return "", err
	}
	mj.State = "done"
	mj.NewSize = st.Size()
	mj.NewMtime = row.FileDate
	mj.StagingPath = ""
	mj.Progress = 100
	mj.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	_ = s.st.UpdateMediaJob(*mj)
	s.ReloadRow(row.Token)
	_, _ = migrate.WriteLedger(s.paths.LedgerCSV, s.st)
	s.EnqueuePreview(s.coverUID(row))
	s.invalidateDedupeAfterMediaChange()
	return backup, nil
}

func probeVideoMeta(ff, path string) (int, int, float64) {
	fp := proc.FindFFprobe(ff)
	if fp == "" {
		return 0, 0, 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, fp, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height", "-of", "csv=p=0", path)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, 0
	}
	parts := strings.Split(strings.TrimSpace(string(out)), ",")
	if len(parts) < 2 {
		return 0, 0, 0
	}
	w, _ := strconv.Atoi(parts[0])
	h, _ := strconv.Atoi(parts[1])
	secs := probeDuration(ff, path, "")
	return w, h, secs
}

func formatClock(secs float64) string {
	total := int(secs)
	if total < 0 {
		total = 0
	}
	if total >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", total/3600, (total%3600)/60, total%60)
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func validateVideo(ff, path string) error {
	fp := proc.FindFFprobe(ff)
	if fp == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, fp, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=codec_type", "-of", "csv=p=0", path)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), "video") {
		return fmt.Errorf("ffprobe 未检测到视频流")
	}
	return nil
}

func (s *Server) handleTranscodeJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	jobs, total, err := s.st.ListMediaJobsFiltered(q.Get("state"), q.Get("preset"), q.Get("q"),
		q.Get("sort"), q.Get("dir"), offset, limit)
	if err != nil {
		bad(w, err.Error())
		return
	}
	for i := range jobs {
		if jobs[i].BackupPath != "" && !fileExists(jobs[i].BackupPath) {
			jobs[i].BackupPath = ""
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "jobs": jobs, "total": total, "offset": offset, "limit": limit,
	})
}

func (s *Server) handleTranscodeCandidates(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	includeCompressed := q.Get("includeCompressed") == "1" || q.Get("includeCompressed") == "true"
	needle := strings.ToLower(strings.TrimSpace(q.Get("q")))

	active, _ := s.st.ActiveMediaJobTokens()
	latest, _ := s.st.LatestDoneMediaJobs()
	s.mu.Lock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	s.mu.Unlock()

	type candidate struct {
		Token     string                       `json:"token"`
		Title     string                       `json:"title"`
		FileName  string                       `json:"fileName"`
		FileSize  string                       `json:"fileSize"`
		Duration  string                       `json:"duration"`
		Res       string                       `json:"res"`
		ActiveJob *store.MediaJob              `json:"activeJob,omitempty"`
		LastJob   *store.MediaJob              `json:"lastJob,omitempty"`
		CanStart  bool                         `json:"canStart"`
		Reason    string                       `json:"reason,omitempty"`
		Probe     *store.MediaProbe            `json:"probe,omitempty"`
		Estimates map[string]transcodeEstimate `json:"estimates,omitempty"`
	}
	var out []candidate
	var pendingProbe []model.Row
	probeBudget := 8
	for _, row := range rows {
		if row.Status != "done" || row.FilePath == "" || !fileExists(row.FilePath) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(row.Token+" "+row.Title+" "+row.FileName), needle) {
			continue
		}
		aj, hasActive := active[row.Token]
		lj, hasLast := latest[row.Token]
		if !includeCompressed && hasLast {
			continue
		}
		c := candidate{
			Token: row.Token, Title: row.Title, FileName: row.FileName,
			FileSize: row.FileSize, Duration: row.Duration, Res: row.Res,
			CanStart: true,
		}
		if hasActive {
			job := aj
			c.ActiveJob = &job
			c.CanStart = false
			c.Reason = "已有压缩任务"
		}
		if hasLast {
			job := lj
			c.LastJob = &job
		}
		if probeBudget > 0 {
			// Cached probes are returned immediately; missing ones are warmed in
			// the background so the candidate list never waits on ffprobe.
			if p, ok, _ := s.st.MediaProbe(s.coverUID(row)); ok {
				info := mediaInfo{VideoCodec: p.VideoCodec, Width: p.Width, Height: p.Height,
					FPS: p.FPS, Bitrate: p.Bitrate, AudioCodec: p.AudioCodec,
					AudioChannels: p.AudioChannels, AudioBitrate: p.AudioBitrate,
					Duration: p.Duration, FileSize: p.FileSize}
				c.Probe = &p
				c.Estimates = map[string]transcodeEstimate{}
				for _, preset := range transcodePresets {
					c.Estimates[preset.ID] = estimateTranscode(info, preset.ID)
				}
			} else {
				probeBudget--
				pendingProbe = append(pendingProbe, row)
			}
		}
		out = append(out, c)
	}
	if len(pendingProbe) > 0 {
		go func(rows []model.Row) {
			for _, row := range rows {
				_, _, _ = s.probeRow(row)
			}
		}(pendingProbe)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	total := len(out)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "rows": out[offset:end], "total": total, "offset": offset, "limit": limit,
	})
}

func (s *Server) handleTranscodeRestore(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	id := strings.TrimSpace(r.PathValue("id"))
	j, ok, err := s.st.MediaJob(id)
	if err != nil || !ok || j.State != "done" || j.BackupPath == "" {
		bad(w, "任务不可恢复")
		return
	}
	if _, err := os.Stat(j.BackupPath); err != nil {
		bad(w, "备份文件不存在")
		return
	}
	row, ok, err := s.st.GetRow(j.Token)
	if err != nil || !ok || row.FilePath != j.OutputPath {
		bad(w, "当前文件已被移动或替换，不能自动恢复")
		return
	}
	discardDir := filepath.Join(s.paths.Root, "cache", "transcode-staging")
	_ = os.MkdirAll(discardDir, 0o755)
	discard := filepath.Join(discardDir, j.ID+".discarded.mp4")
	_ = os.Remove(discard)
	if err := os.Rename(row.FilePath, discard); err != nil {
		bad(w, "暂存当前文件失败")
		return
	}
	if err := os.Rename(j.BackupPath, row.FilePath); err != nil {
		_ = os.Rename(discard, row.FilePath)
		bad(w, "恢复备份失败")
		return
	}
	row.FileSize = strconv.FormatInt(j.OldSize, 10)
	row.FileDate = j.OldMtime
	if w, h, secs := probeVideoMeta(s.ffmpegPath(), row.FilePath); w > 0 && h > 0 {
		row.Res = fmt.Sprintf("%dx%d", w, h)
		if secs > 0 {
			row.Seconds = strconv.FormatFloat(secs, 'f', 2, 64)
			row.Duration = formatClock(secs)
		}
	}
	if err := s.st.UpsertRows([]model.Row{row}); err != nil {
		_ = os.Rename(discard, row.FilePath)
		_ = os.Rename(j.BackupPath, row.FilePath)
		bad(w, "更新条目失败")
		return
	}
	j.State, j.BackupPath, j.FinishedAt = "rolled_back", "", time.Now().Format("2006-01-02 15:04:05")
	_ = s.st.UpdateMediaJob(j)
	s.ReloadRow(row.Token)
	_, _ = migrate.WriteLedger(s.paths.LedgerCSV, s.st)
	s.EnqueuePreview(s.coverUID(row))
	s.invalidateDedupeAfterMediaChange()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTranscodePurge(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	id := strings.TrimSpace(r.PathValue("id"))
	j, ok, err := s.st.MediaJob(id)
	if err != nil || !ok {
		bad(w, "任务不存在")
		return
	}
	if j.BackupPath != "" {
		_ = os.Remove(j.BackupPath)
	}
	j.BackupPath = ""
	j.Error = "备份已清理"
	_ = s.st.UpdateMediaJob(j)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTranscodeCleanup(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	jobs, _ := s.st.ListMediaJobs(500)
	cutoff := time.Now().AddDate(0, 0, -7)
	removed := 0
	for _, j := range jobs {
		if j.State != "done" && j.State != "rolled_back" {
			continue
		}
		if j.BackupPath == "" {
			continue
		}
		st, err := os.Stat(j.BackupPath)
		if err != nil || st.ModTime().After(cutoff) {
			continue
		}
		if os.Remove(j.BackupPath) == nil {
			j.BackupPath = ""
			j.Error = "过期备份已清理"
			_ = s.st.UpdateMediaJob(j)
			removed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": removed})
}

func (s *Server) recoverTranscodeJobs() {
	jobs, err := s.st.NonTerminalMediaJobs()
	if err != nil {
		return
	}
	for _, j := range jobs {
		switch j.State {
		case "swapping":
			backupOK := j.BackupPath != "" && fileExists(j.BackupPath)
			targetOK := j.OutputPath != "" && fileExists(j.OutputPath)
			switch {
			case backupOK && !targetOK:
				_ = os.MkdirAll(filepath.Dir(j.OutputPath), 0o755)
				if os.Rename(j.BackupPath, j.OutputPath) == nil {
					j.State, j.BackupPath = "rolled_back", ""
					if row, ok, _ := s.st.GetRow(j.Token); ok && row.FilePath == j.OutputPath {
						row.FileSize = strconv.FormatInt(j.OldSize, 10)
						row.FileDate = j.OldMtime
						_ = s.st.UpsertRows([]model.Row{row})
						s.ReloadRow(row.Token)
					}
				}
			case backupOK && targetOK:
				j.State = "done"
			default:
				j.State = "failed"
			}
		default:
			if j.StagingPath != "" {
				_ = os.Remove(j.StagingPath)
			}
			j.State = "failed"
			j.Error = "应用重启，任务未完成"
		}
		j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		_ = s.st.UpdateMediaJob(j)
	}
}

func (s *Server) invalidateDedupeAfterMediaChange() {
	s.dedupeMu.Lock()
	s.dedupeReport = nil
	s.dedupeMu.Unlock()
	_ = os.Remove(filepath.Join(s.paths.DataDir, "dedupe.json"))
}

func (s *Server) setTranscodeCurrent(job *transcodeJob, token string) {
	s.transcodeMu.Lock()
	job.Current = token
	job.State = "running"
	job.Progress = 0
	job.Speed = ""
	s.transcodeMu.Unlock()
}

func (s *Server) setTranscodeError(job *transcodeJob, msg string) {
	s.transcodeMu.Lock()
	job.Error = msg
	s.transcodeMu.Unlock()
	s.logbuf.Add("transcode", msg)
}

func (s *Server) finishTranscode(job *transcodeJob, state, errText string) {
	s.transcodeMu.Lock()
	job.Running = false
	job.State = state
	if errText != "" {
		job.Error = errText
	}
	job.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	s.transcodeCancel = nil
	s.transcodeMu.Unlock()
	s.mu.Lock()
	s.rev++
	s.mu.Unlock()
	s.invalidateStorageOverview()
}
