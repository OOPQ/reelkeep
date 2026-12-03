package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/source"
)

// scrapeJob 是一次抓取任务（同一时间只允许一个）。
type scrapeJob struct {
	mu     sync.Mutex
	Source string
	Rank   string
	Pages  []int
	Limit  int
	Skip   int
	// DetailWorkers/IncrementalDays 是本次抓取的范围参数（0 = 用默认值）。
	DetailWorkers   int
	IncrementalDays int
	TargetURL       string
	TargetURLs      []string
	Running         bool
	Started         time.Time
	Finished        time.Time
	Phase           string
	Done            int
	Total           int
	Added           int
	Updated         int
	Staged          int
	Skipped         int
	Failed          int
	AddedTokens     []string
	Err             string
	Logs            []string
	Cancel          context.CancelFunc
	// Report 是本轮抓取的字段诊断（可为 nil）。
	Report *source.ScrapeReport
}

func (j *scrapeJob) logf(format string, args ...any) {
	line := fmt.Sprintf("%s %s", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
	j.mu.Lock()
	j.Logs = append(j.Logs, line)
	if len(j.Logs) > 200 {
		j.Logs = j.Logs[len(j.Logs)-200:]
	}
	j.mu.Unlock()
}

func (j *scrapeJob) setPhase(phase string) {
	j.mu.Lock()
	j.Phase = phase
	j.mu.Unlock()
}

func (j *scrapeJob) progress(done, total int) {
	j.mu.Lock()
	j.Done = done
	if total > 0 {
		j.Total = total
	}
	j.mu.Unlock()
}

func (j *scrapeJob) finish(err error) {
	j.mu.Lock()
	j.Running = false
	j.Finished = time.Now()
	j.Phase = "done"
	if err != nil {
		j.Err = err.Error()
	}
	j.mu.Unlock()
}

func (j *scrapeJob) isRunning() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Running
}

func (j *scrapeJob) info() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	elapsed := 0.0
	if j.Running {
		elapsed = time.Since(j.Started).Seconds()
	} else if !j.Finished.IsZero() {
		elapsed = j.Finished.Sub(j.Started).Seconds()
	}
	speed, eta := 0.0, 0.0
	if elapsed > 0 && j.Done > 0 {
		speed = float64(j.Done) / elapsed
		if j.Total > j.Done {
			eta = float64(j.Total-j.Done) / speed
		}
	}
	progress := map[string]any{
		"phase": j.Phase, "done": j.Done, "total": j.Total,
		"elapsed": round1(elapsed), "speed": round1(speed), "eta": round1(eta),
		"at":    time.Now().Format("15:04:05"),
		"added": j.Added, "updated": j.Updated, "staged": j.Staged,
		"count": j.Staged, "failed": j.Failed,
		"addedTokens": append([]string{}, j.AddedTokens...),
		"kind":        "scrape", "error": j.Err,
	}
	if !j.Finished.IsZero() {
		progress["finishedAt"] = j.Finished.UnixMilli()
	}
	return map[string]any{
		"running":  j.Running,
		"elapsed":  round1(elapsed),
		"rank":     j.Rank,
		"progress": progress,
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// jobInfo 返回给 /api/state 的 job 字段；结束 60 秒后自动清理。
func (s *Server) jobInfo() any {
	s.jobMu.Lock()
	j := s.job
	if j == nil {
		s.jobMu.Unlock()
		return nil
	}
	if !j.isRunning() {
		j.mu.Lock()
		finished := j.Finished
		j.mu.Unlock()
		if !finished.IsZero() && time.Since(finished) > 60*time.Second {
			s.job = nil
			s.jobMu.Unlock()
			return nil
		}
	}
	s.jobMu.Unlock()
	return j.info()
}

// handleJobCancel 取消当前抓取。
func (s *Server) handleJobCancel(w http.ResponseWriter, r *http.Request) {
	s.jobMu.Lock()
	j := s.job
	s.jobMu.Unlock()
	if j == nil || !j.isRunning() {
		bad(w, "没有正在运行的抓取任务")
		return
	}
	j.mu.Lock()
	cancel := j.Cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.logbuf.Add("scrape", "已请求取消抓取")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
