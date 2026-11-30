package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/cover"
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
	row, ok := s.rowByToken(token)
	if !ok {
		return
	}
	uid := s.coverUID(row)
	if uid == "" {
		return
	}
	if err := s.st.EnsureCoverAsset(uid, coverURL, "remote"); err != nil {
		return
	}
	select {
	case s.coverWake <- struct{}{}:
	default:
	}
}

func (s *Server) coverUID(row model.Row) string {
	uid := strings.TrimSpace(row.UID)
	if uid == "" {
		uid = model.MediaUID(row.Source, row.SourceID, row.Token)
	}
	return uid
}

func (s *Server) rowByUID(uid string) (model.Row, bool) {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return model.Row{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.rows {
		if s.coverUID(s.rows[i]) == uid {
			return s.rows[i], true
		}
	}
	return model.Row{}, false
}

func (s *Server) seedCoverTasks() {
	if s.st != nil {
		_ = s.st.MigrateCoverAssets()
	}
	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	s.mu.RUnlock()
	for _, row := range rows {
		if row.Token == "" || (row.CoverURL == "" && row.FilePath == "") {
			continue
		}
		uid := s.coverUID(row)
		if uid == "" {
			continue
		}
		if st, err := os.Stat(s.coverPath(row.Token)); err == nil && st.Size() > 1024 {
			_ = s.st.SetCoverAssetReady(uid, fileVersion(s.coverPath(row.Token)), s.coverPath(row.Token), "image/jpeg", st.Size())
			continue
		}
		if b, err := os.ReadFile(s.legacyCoverPath(row.Token)); err == nil && len(b) > 1024 {
			if s.saveCover(row.Token, b) == nil {
				continue
			}
		}
		_ = s.st.EnsureCoverAsset(uid, row.CoverURL, "remote")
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
		tasks, err := s.st.ClaimCoverAssets(time.Now().Format("2006-01-02 15:04:05"), batch)
		if err != nil || len(tasks) == 0 {
			return
		}
		var wg sync.WaitGroup
		for _, task := range tasks {
			task := task
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.processCoverAsset(ctx, task)
			}()
		}
		wg.Wait()
		if len(tasks) < batch {
			return
		}
	}
}

func (s *Server) processCoverAsset(ctx context.Context, asset store.CoverAsset) {
	row, ok := s.rowByUID(asset.UID)
	if !ok {
		_ = s.st.SetCoverAssetState(asset.UID, "unavailable", "", "台账里没有这个 uid", asset.Attempts+1)
		return
	}
	path := s.coverPath(row.Token)
	if st, err := os.Stat(path); err == nil && st.Size() > 1024 {
		_ = s.st.SetCoverAssetReady(asset.UID, fileVersion(path), path, "image/jpeg", st.Size())
		s.BumpCover()
		return
	}
	attempts := asset.Attempts + 1
	lastErr := ""
	if asset.SourceURL != "" && attempts <= 3 {
		if u, err := url.Parse(asset.SourceURL); err == nil && u.Hostname() != "" {
			host := strings.ToLower(u.Hostname())
			if s.coverHostAllowed(host) {
				cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				b, err := s.fetchImageWithReferer(cctx, asset.SourceURL, row.PageURL)
				cancel()
				if err == nil && len(b) > 1024 {
					s.coverHostResult(host, true)
					if saveErr := s.saveCover(row.Token, b); saveErr == nil {
						if st, statErr := os.Stat(path); statErr == nil {
							_ = s.st.SetCoverAssetReady(asset.UID, fileVersion(path), path, "image/jpeg", st.Size())
						}
						s.Bump(true)
						return
					} else {
						lastErr = saveErr.Error()
					}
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
	if row.FilePath != "" {
		cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := s.generateFrameCover(cctx, row)
		cancel()
		if err == nil {
			if st, statErr := os.Stat(path); statErr == nil {
				_ = s.st.SetCoverAssetReady(asset.UID, fileVersion(path), path, "image/jpeg", st.Size())
			}
			s.Bump(true)
			return
		}
		lastErr = "第一帧封面失败: " + err.Error()
	}
	if attempts >= 5 {
		_ = s.st.SetCoverAssetState(asset.UID, "failed", "", lastErr, attempts)
		return
	}
	delay := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour}[attempts-1]
	_ = s.st.SetCoverAssetState(asset.UID, "retry", time.Now().Add(delay).Format("2006-01-02 15:04:05"), lastErr, attempts)
}

func fileVersion(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// storeCoverTask 避免 api 依赖 store 的具体类型名过长。

func (s *Server) saveCover(token string, b []byte) error {
	if err := os.MkdirAll(s.paths.Covers, 0o755); err != nil {
		return err
	}
	normalized, err := cover.Normalize(b)
	if err != nil {
		return fmt.Errorf("封面格式不支持: %w", err)
	}
	b = normalized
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
	if row, ok := s.rowByToken(token); ok && s.st != nil {
		if uid := s.coverUID(row); uid != "" {
			if st, err := os.Stat(s.coverPath(token)); err == nil {
				_ = s.st.SetCoverAssetReady(uid, fileVersion(s.coverPath(token)), s.coverPath(token), "image/jpeg", st.Size())
			}
		}
	}
	s.BumpCover()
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
	if s.st != nil {
		if uid := s.coverUID(row); uid != "" {
			if st, err := os.Stat(s.coverPath(row.Token)); err == nil {
				_ = s.st.SetCoverAssetReady(uid, fileVersion(s.coverPath(row.Token)), s.coverPath(row.Token), "image/jpeg", st.Size())
			}
		}
	}
	s.BumpCover()
	return nil
}
