package api

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/store"
)

// StartCoverWorker 消费持久化的封面任务：远端封面失败后回退到视频第一帧。
func (s *Server) StartCoverWorker(ctx context.Context) {
	if s.st == nil || s.coverCancel != nil {
		return
	}
	workerCtx, cancel := context.WithCancel(ctx)
	s.coverCancel = cancel
	_ = s.st.ResetCoverTasksProcessing()
	_ = s.st.ResetFailedCoverTasks()
	go func() {
		s.seedCoverTasks()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			s.runCoverQueue(workerCtx)
			select {
			case <-workerCtx.Done():
				return
			case <-s.coverWake:
			case <-ticker.C:
			}
		}
	}()
}

func (s *Server) StopCoverWorker() {
	if s.coverCancel != nil {
		s.coverCancel()
		s.coverCancel = nil
	}
}

func (s *Server) EnqueueCoverTask(token, coverURL string) {
	if s.st == nil || token == "" {
		return
	}
	if err := s.st.EnsureCoverTask(token, coverURL); err != nil {
		return
	}
	select {
	case s.coverWake <- struct{}{}:
	default:
	}
}

func (s *Server) seedCoverTasks() {
	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	s.mu.RUnlock()
	for _, row := range rows {
		if row.Token == "" || (row.CoverURL == "" && row.FilePath == "") {
			continue
		}
		if _, err := os.Stat(s.coverPath(row.Token)); err == nil {
			continue
		}
		_ = s.st.EnsureCoverTask(row.Token, row.CoverURL)
	}
}

func (s *Server) runCoverQueue(ctx context.Context) {
	// 每次唤醒连续消费几批，而不是「一批 3 条、然后等 15 秒」：
	// 条目多的时候（一次抓取几百条）旧实现要几十分钟才轮到新条目出封面。
	const (
		batch  = 6
		rounds = 5
	)
	for round := 0; round < rounds; round++ {
		if ctx.Err() != nil {
			return
		}
		tasks, err := s.st.ClaimCoverTasks(time.Now().Format("2006-01-02 15:04:05"), batch)
		if err != nil || len(tasks) == 0 {
			return
		}
		var wg sync.WaitGroup
		for _, task := range tasks {
			task := task
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.processCoverTask(ctx, task)
			}()
		}
		wg.Wait()
		if len(tasks) < batch {
			return
		}
	}
}

func (s *Server) processCoverTask(ctx context.Context, task store.CoverTask) {
	row, ok := s.rowByToken(task.Token)
	if !ok {
		_ = s.st.FinishCoverTask(task.Token, "failed", task.Attempts+1, "", "台账里没有这个 token")
		return
	}
	if _, err := os.Stat(s.coverPath(task.Token)); err == nil {
		_ = s.st.FinishCoverTask(task.Token, "done", task.Attempts, "", "")
		return
	}
	attempts := task.Attempts + 1
	lastErr := ""
	if task.URL != "" && attempts <= 1 {
		if u, err := url.Parse(task.URL); err == nil && u.Hostname() != "" {
			host := strings.ToLower(u.Hostname())
			if s.coverHostAllowed(host) {
				cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				b, err := s.fetchImage(cctx, task.URL)
				cancel()
				if err == nil && len(b) > 1024 {
					s.coverHostResult(host, true)
					if s.saveCover(task.Token, b) == nil {
						_ = s.st.FinishCoverTask(task.Token, "done", attempts, "", "")
						s.Bump(true)
						return
					}
					lastErr = "写入封面缓存失败"
				} else {
					s.coverHostResult(host, false)
					if err != nil {
						lastErr = err.Error()
					} else {
						lastErr = "封面内容过小"
					}
				}
			} else {
				lastErr = "封面 host 已熔断"
			}
		}
	}
	// 远端不可用/失败：用视频第一帧作为兜底封面。
	if row.FilePath != "" {
		cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := s.generateFrameCover(cctx, row)
		cancel()
		if err == nil {
			_ = s.st.FinishCoverTask(task.Token, "done", attempts, "", "")
			s.Bump(true)
			return
		}
		lastErr = "第一帧封面失败: " + err.Error()
	}
	_ = os.WriteFile(s.coverPath(task.Token)+".missing", nil, 0o644)
	if attempts >= 5 {
		_ = s.st.FinishCoverTask(task.Token, "failed", attempts, "", lastErr)
		return
	}
	delay := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour}[attempts-1]
	_ = s.st.FinishCoverTask(task.Token, "pending", attempts, time.Now().Add(delay).Format("2006-01-02 15:04:05"), lastErr)
}

// storeCoverTask 避免 api 依赖 store 的具体类型名过长。

func (s *Server) saveCover(token string, b []byte) error {
	if err := os.MkdirAll(s.paths.Covers, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.paths.Covers, "cover-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), s.coverPath(token)); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	_ = os.Remove(s.coverPath(token) + ".missing")
	s.makeThumb(token, s.coverPath(token))
	return nil
}

func (s *Server) generateFrameCover(ctx context.Context, row model.Row) error {
	if row.FilePath == "" {
		return fmt.Errorf("没有本地文件")
	}
	s.cfgMu.Lock()
	ffmpeg := proc.FindFFmpeg(s.settings.FFmpegPath)
	s.cfgMu.Unlock()
	if ffmpeg == "" {
		return fmt.Errorf("未配置 ffmpeg")
	}
	tmp := filepath.Join(s.paths.Covers, row.Token+".frame.tmp.jpg")
	_ = os.MkdirAll(s.paths.Covers, 0o755)
	_ = os.Remove(tmp)
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", "0", "-i", row.FilePath,
		"-frames:v", "1", "-vf", "scale=720:-2", "-q:v", "3", tmp)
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
		return fmt.Errorf("%s", msg)
	}
	st, err := os.Stat(tmp)
	if err != nil || st.Size() <= 1024 {
		_ = os.Remove(tmp)
		return fmt.Errorf("第一帧输出为空")
	}
	if err := os.Rename(tmp, s.coverPath(row.Token)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(s.coverPath(row.Token) + ".missing")
	s.makeThumb(row.Token, s.coverPath(row.Token))
	return nil
}
