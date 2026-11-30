package api

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/store"
)

func (s *Server) previewDir() string {
	if strings.TrimSpace(s.paths.Previews) != "" {
		return s.paths.Previews
	}
	return filepath.Join(s.paths.Covers, "previews")
}

func (s *Server) previewPath(uid string) string {
	return filepath.Join(s.previewDir(), uid+".mp4")
}

func (s *Server) previewGifPath(uid string) string {
	return filepath.Join(s.previewDir(), uid+".gif")
}

func (s *Server) StartPreviewWorker(ctx context.Context) {
	if s.st == nil || s.previewCancel != nil {
		return
	}
	workerCtx, cancel := context.WithCancel(ctx)
	s.previewCancel = cancel
	_ = os.MkdirAll(s.previewDir(), 0o755)
	s.recoverTranscodeJobs()
	go func() {
		s.upgradePreviewStrategy()
		s.cleanupPreviews()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			s.runPreviewQueue(workerCtx)
			select {
			case <-workerCtx.Done():
				return
			case <-s.previewWake:
			case <-ticker.C:
			}
		}
	}()
}

func (s *Server) upgradePreviewStrategy() {
	marker := filepath.Join(s.paths.DataDir, "preview.strategy")
	if b, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(b)) == "3" {
		return
	}
	_ = s.st.ClearPreviewAssets()
	_ = os.RemoveAll(s.previewDir())
	_ = os.MkdirAll(s.previewDir(), 0o755)
	_ = os.WriteFile(marker, []byte("3"), 0o644)
}

func (s *Server) cleanupPreviews() {
	cutoff := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")
	items, err := s.st.CleanupPreviewAssets(cutoff)
	if err != nil {
		return
	}
	for _, a := range items {
		if a.FilePath != "" {
			_ = os.Remove(a.FilePath)
		}
	}
}

func (s *Server) StopPreviewWorker() {
	if s.previewCancel != nil {
		s.previewCancel()
		s.previewCancel = nil
	}
}

func (s *Server) EnqueuePreview(uid string) {
	uid = strings.TrimSpace(uid)
	if uid == "" || s.st == nil {
		return
	}
	row, ok := s.rowByUID(uid)
	if !ok || row.FilePath == "" {
		return
	}
	st, err := os.Stat(row.FilePath)
	if err != nil || st.IsDir() {
		return
	}
	_ = s.st.EnsurePreviewAsset(uid, row.FilePath, st.Size(), st.ModTime().Format("2006-01-02 15:04:05"))
	select {
	case s.previewWake <- struct{}{}:
	default:
	}
}

func (s *Server) runPreviewQueue(ctx context.Context) {
	tasks, err := s.st.ClaimPreviewAssets(time.Now().Format("2006-01-02 15:04:05"), 1)
	if err != nil || len(tasks) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, task := range tasks {
		task := task
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.processPreviewAsset(ctx, task)
		}()
	}
	wg.Wait()
}

func (s *Server) processPreviewAsset(ctx context.Context, asset store.PreviewAsset) {
	row, ok := s.rowByUID(asset.UID)
	if !ok || row.FilePath == "" {
		_ = s.st.FinishPreviewAsset(asset.UID, "unavailable", "", "", 0, 0, 0, 0, asset.Attempts+1, "", "没有本地视频文件")
		return
	}
	if _, err := os.Stat(row.FilePath); err != nil {
		_ = s.st.FinishPreviewAsset(asset.UID, "unavailable", "", "", 0, 0, 0, 0, asset.Attempts+1, "", "源文件不存在")
		return
	}
	ff := s.ffmpegPath()
	if ff == "" {
		_ = s.st.FinishPreviewAsset(asset.UID, "unavailable", "", "", 0, 0, 0, 0, asset.Attempts+1, "", "未配置 ffmpeg")
		return
	}
	out := s.previewPath(asset.UID)
	if err := s.renderMontage(ctx, ff, row.FilePath, out, row.Seconds); err == nil {
		if fi, statErr := os.Stat(out); statErr == nil && fi.Size() > 1024 && fi.Size() <= 12<<20 {
			version := fileVersion(out)
			_ = s.st.FinishPreviewAsset(asset.UID, "ready", version, out, 8000, 640, 0, fi.Size(), 0, "", "")
			s.BumpPreview()
			s.Bump(false)
			return
		}
		_ = os.Remove(out)
	}
	// GIF fallback for environments where H.264 playback fails.
	gifOut := s.previewGifPath(asset.UID)
	gifStart := previewStart(ff, row.FilePath, row.Seconds)
	if err := s.renderGIF(ctx, ff, row.FilePath, gifOut, gifStart, 480, 12, 192); err != nil {
		attempts := asset.Attempts + 1
		lastErr := err.Error()
		if attempts >= 3 {
			_ = s.st.FinishPreviewAsset(asset.UID, "failed", "", "", 0, 0, 0, 0, attempts, "", lastErr)
			return
		}
		delay := []time.Duration{2 * time.Minute, 10 * time.Minute, time.Hour}[attempts-1]
		_ = s.st.FinishPreviewAsset(asset.UID, "retry", "", "", 0, 0, 0, 0, attempts, time.Now().Add(delay).Format("2006-01-02 15:04:05"), lastErr)
		return
	}
	fi, err := os.Stat(gifOut)
	if err != nil || fi.Size() <= 1024 {
		_ = s.st.FinishPreviewAsset(asset.UID, "failed", "", "", 0, 0, 0, 0, asset.Attempts+1, "", "GIF 输出为空")
		return
	}
	if fi.Size() > 6<<20 {
		_ = os.Remove(gifOut)
		_ = s.st.FinishPreviewAsset(asset.UID, "failed", "", "", 0, 0, 0, 0, asset.Attempts+1, "", "GIF 超过 6MB，已跳过")
		return
	}
	version := fileVersion(gifOut)
	_ = s.st.FinishPreviewAsset(asset.UID, "ready", version, gifOut, 4000, 480, 0, fi.Size(), 0, "", "")
	s.BumpPreview()
	s.Bump(false)
}

func previewStart(ff, input, secondsText string) float64 {
	d := probeDuration(ff, input, secondsText)
	if d <= 1.5 {
		return 0
	}
	// Start in the first third, not at 0: intros/title cards are usually static.
	start := d * 0.3
	if start < 0.5 {
		start = 0.5
	}
	if start > 30 {
		start = 30
	}
	return start
}

func probeDuration(ff, input, secondsText string) float64 {
	d := 0.0
	if fp := proc.FindFFprobe(ff); fp != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		cmd := exec.CommandContext(ctx, fp, "-v", "error", "-show_entries", "format=duration",
			"-of", "default=nw=1:nk=1", input)
		proc.HideWindow(cmd)
		out, err := cmd.Output()
		cancel()
		if err == nil {
			d, _ = strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		}
	}
	if d <= 0 {
		d, _ = strconv.ParseFloat(strings.TrimSpace(secondsText), 64)
	}
	return d
}

func montageStarts(duration float64) []float64 {
	if duration <= 0 {
		return nil
	}
	if duration <= 6 {
		return []float64{duration * 0.15}
	}
	if duration <= 12 {
		return []float64{duration * 0.15, duration * 0.55}
	}
	// Four samples spread across the middle of the film. Each clip is 2s.
	return []float64{duration * 0.12, duration * 0.34, duration * 0.56, duration * 0.78}
}

func (s *Server) renderMontage(ctx context.Context, ff, input, output, secondsText string) error {
	duration := probeDuration(ff, input, secondsText)
	starts := montageStarts(duration)
	if len(starts) == 0 {
		return errors.New("无法读取视频时长")
	}
	_ = os.MkdirAll(filepath.Dir(output), 0o755)
	tmp := output + ".part.mp4"
	_ = os.Remove(tmp)
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	valid := 0
	for _, start := range starts {
		clipDuration := 2.0
		if start+clipDuration > duration {
			clipDuration = duration - start
		}
		if clipDuration < 0.4 {
			continue
		}
		args = append(args,
			"-ss", strconv.FormatFloat(start, 'f', 2, 64),
			"-t", strconv.FormatFloat(clipDuration, 'f', 2, 64),
			"-i", input)
		valid++
	}
	if valid == 0 {
		return errors.New("没有可用的预览片段")
	}
	var filter strings.Builder
	for i := 0; i < valid; i++ {
		fmt.Fprintf(&filter, "[%d:v]scale=640:-2:flags=lanczos,fps=15,setpts=PTS-STARTPTS[v%d];", i, i)
	}
	for i := 0; i < valid; i++ {
		fmt.Fprintf(&filter, "[v%d]", i)
	}
	fmt.Fprintf(&filter, "concat=n=%d:v=1:a=0[out]", valid)
	args = append(args, "-filter_complex", filter.String(), "-map", "[out]",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "24",
		"-an", "-movflags", "+faststart", "-f", "mp4", tmp)
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ff, args...)
	proc.HideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(tmp)
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return errors.New(msg)
	}
	if st, err := os.Stat(tmp); err != nil || st.Size() <= 1024 {
		_ = os.Remove(tmp)
		return errors.New("预览视频为空")
	}
	return os.Rename(tmp, output)
}

func (s *Server) renderGIF(ctx context.Context, ff, input, output string, start float64, width, fps, colors int) error {
	_ = os.MkdirAll(filepath.Dir(output), 0o755)
	tmp := output + ".part.gif"
	_ = os.Remove(tmp)
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	vf := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=%d[p];[s1][p]paletteuse=dither=bayer", fps, width, colors)
	cmd := exec.CommandContext(ctx, ff,
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", strconv.FormatFloat(start, 'f', 2, 64),
		"-t", "4", "-i", input,
		"-vf", vf, "-an", "-loop", "0", "-f", "gif", tmp)
	proc.HideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(tmp)
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return errors.New(msg)
	}
	if st, err := os.Stat(tmp); err != nil || st.Size() <= 1024 {
		_ = os.Remove(tmp)
		return errors.New("GIF 输出为空")
	}
	if err := os.Rename(tmp, output); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
