package cover

import (
	"context"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

type circuit struct {
	failures  int
	openUntil time.Time
}

// HostAllowed 判断封面 host 是否处于熔断状态。
func (s *Service) HostAllowed(host string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hosts == nil {
		s.hosts = map[string]*circuit{}
	}
	c := s.hosts[host]
	return c == nil || time.Now().After(c.openUntil)
}

// HostResult 记录 host 的下载结果：连续失败 3 次熔断 10 分钟。
func (s *Service) HostResult(host string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hosts == nil {
		s.hosts = map[string]*circuit{}
	}
	c := s.hosts[host]
	if c == nil {
		c = &circuit{}
		s.hosts[host] = c
	}
	if ok {
		c.failures = 0
		c.openUntil = time.Time{}
		return
	}
	c.failures++
	if c.failures >= 3 {
		c.openUntil = time.Now().Add(10 * time.Minute)
	}
}

// Start 消费持久化的封面任务：远端封面失败后回退到视频第一帧。
func (s *Service) Start(ctx context.Context) {
	if s.d.Store == nil || s.cancel != nil {
		return
	}
	workerCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	_ = s.d.Store.ResetCoverTasksProcessing()
	_ = s.d.Store.ResetFailedCoverTasks()
	go func() {
		s.seed()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			s.runQueue(workerCtx)
			select {
			case <-workerCtx.Done():
				return
			case <-s.wake:
			case <-ticker.C:
			}
		}
	}()
}

func (s *Service) Stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

// Enqueue 为条目登记封面任务并唤醒 worker。
func (s *Service) Enqueue(token, coverURL string) {
	if s.d.Store == nil || token == "" || s.d.LookupToken == nil {
		return
	}
	row, ok := s.d.LookupToken(token)
	if !ok {
		return
	}
	uid := CoverUID(row)
	if uid == "" {
		return
	}
	if err := s.d.Store.EnsureCoverAsset(uid, coverURL, "remote"); err != nil {
		return
	}
	s.Wake()
}

// Wake 唤醒 worker 立即消费队列（调用方已自行写入封面资产时使用）。
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) seed() {
	if s.d.Store == nil {
		return
	}
	_ = s.d.Store.MigrateCoverAssets()
	var rows []model.Row
	if s.d.Rows != nil {
		rows = s.d.Rows()
	}
	for _, row := range rows {
		if row.Token == "" || (row.CoverURL == "" && row.FilePath == "") {
			continue
		}
		uid := CoverUID(row)
		if uid == "" {
			continue
		}
		path := s.CoverPath(row.Token)
		if st, err := os.Stat(path); err == nil && st.Size() > 1024 {
			_ = s.d.Store.SetCoverAssetReady(uid, FileVersion(path), path, "image/jpeg", st.Size())
			continue
		}
		if b, err := os.ReadFile(s.LegacyCoverPath(row.Token)); err == nil && len(b) > 1024 {
			if s.SaveCover(row.Token, b) == nil {
				continue
			}
		}
		_ = s.d.Store.EnsureCoverAsset(uid, row.CoverURL, "remote")
	}
}

func (s *Service) runQueue(ctx context.Context) {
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
		tasks, err := s.d.Store.ClaimCoverAssets(time.Now().Format("2006-01-02 15:04:05"), batch)
		if err != nil || len(tasks) == 0 {
			return
		}
		var wg sync.WaitGroup
		for _, task := range tasks {
			task := task
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.ProcessAsset(ctx, task)
			}()
		}
		wg.Wait()
		if len(tasks) < batch {
			return
		}
	}
}

// ProcessAsset 处理一条封面资产：远端下载 → 失败重试 → 回退视频第一帧。
func (s *Service) ProcessAsset(ctx context.Context, asset store.CoverAsset) {
	if s.d.Store == nil {
		return
	}
	if s.d.LookupUID == nil {
		_ = s.d.Store.SetCoverAssetState(asset.UID, "unavailable", "", "台账里没有这个 uid", asset.Attempts+1)
		return
	}
	row, ok := s.d.LookupUID(asset.UID)
	if !ok {
		_ = s.d.Store.SetCoverAssetState(asset.UID, "unavailable", "", "台账里没有这个 uid", asset.Attempts+1)
		return
	}
	path := s.CoverPath(row.Token)
	if st, err := os.Stat(path); err == nil && st.Size() > 1024 {
		_ = s.d.Store.SetCoverAssetReady(asset.UID, FileVersion(path), path, "image/jpeg", st.Size())
		s.coverChanged()
		return
	}
	attempts := asset.Attempts + 1
	lastErr := ""
	if asset.SourceURL != "" && attempts <= 3 {
		if u, err := url.Parse(asset.SourceURL); err == nil && u.Hostname() != "" {
			host := strings.ToLower(u.Hostname())
			if s.HostAllowed(host) {
				cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				b, err := s.FetchImageWithReferer(cctx, asset.SourceURL, row.PageURL)
				cancel()
				if err == nil && len(b) > 1024 {
					s.HostResult(host, true)
					if saveErr := s.SaveCover(row.Token, b); saveErr == nil {
						if st, statErr := os.Stat(path); statErr == nil {
							_ = s.d.Store.SetCoverAssetReady(asset.UID, FileVersion(path), path, "image/jpeg", st.Size())
						}
						s.bump(true)
						return
					} else {
						lastErr = saveErr.Error()
					}
				} else {
					s.HostResult(host, false)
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
		err := s.GenerateFrameCover(cctx, row)
		cancel()
		if err == nil {
			if st, statErr := os.Stat(path); statErr == nil {
				_ = s.d.Store.SetCoverAssetReady(asset.UID, FileVersion(path), path, "image/jpeg", st.Size())
			}
			s.bump(true)
			return
		}
		lastErr = "第一帧封面失败: " + err.Error()
	}
	if attempts >= 5 {
		_ = s.d.Store.SetCoverAssetState(asset.UID, "failed", "", lastErr, attempts)
		return
	}
	delay := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour}[attempts-1]
	_ = s.d.Store.SetCoverAssetState(asset.UID, "retry", time.Now().Add(delay).Format("2006-01-02 15:04:05"), lastErr, attempts)
}
