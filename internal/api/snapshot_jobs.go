package api

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/proc"
)

// ---------- 时间轴快照 ----------

type snapshotJob struct {
	ID         string  `json:"id"`
	Token      string  `json:"token"`
	Time       float64 `json:"time"`
	Name       string  `json:"name"`
	Path       string  `json:"-"`
	Status     string  `json:"status"`
	Error      string  `json:"error,omitempty"`
	StartedAt  string  `json:"startedAt"`
	FinishedAt string  `json:"finishedAt,omitempty"`
}

func (s *Server) handleSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string  `json:"token"`
		Time  float64 `json:"time"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	token := strings.TrimSpace(body.Token)
	if !validToken(token) {
		bad(w, "token 不合法")
		return
	}
	token = s.st.ResolveToken(token)
	s.mu.RLock()
	rows := s.rows
	idx := s.index
	file, ok := resolveFileIn(rows, idx, s.paths.Content, token)
	s.mu.RUnlock()
	if !ok {
		bad(w, "本地没有这个文件，无法快照")
		return
	}
	ff := s.ffmpegPath()
	if ff == "" {
		bad(w, "没有找到 FFmpeg，请在设置里填写路径")
		return
	}
	if body.Time < 0 {
		body.Time = 0
	}
	if err := os.MkdirAll(s.paths.Snapshots, 0o755); err != nil {
		bad(w, err.Error())
		return
	}
	now := time.Now()
	name := fmt.Sprintf("%s_%.3f_%s%03d.jpg", token, body.Time, now.Format("20060102150405"), now.Nanosecond()/1e6)
	out := filepath.Join(s.paths.Snapshots, name)
	id := strconv.FormatInt(now.UnixNano(), 36)
	if len(id) > 10 {
		id = id[:10]
	}

	s.snapMu.Lock()
	s.cleanupSnapJobsLocked()
	running := 0
	for _, j := range s.snapJobs {
		if j.Status == "running" {
			running++
		}
	}
	if running >= 2 {
		s.snapMu.Unlock()
		bad(w, "已有 2 个快照任务在生成，请稍后再试")
		return
	}
	job := &snapshotJob{
		ID: id, Token: token, Time: body.Time, Name: name, Path: out,
		Status: "running", StartedAt: now.Format("2006-01-02 15:04:05"),
	}
	s.snapJobs[id] = job
	s.snapMu.Unlock()

	go s.runSnapshot(ff, job, file, out)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "pending": true, "id": id, "name": name, "time": body.Time,
	})
}

func (s *Server) runSnapshot(ff string, job *snapshotJob, input, out string) {
	timeText := strconv.FormatFloat(job.Time, 'f', 3, 64)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	args := []string{"-hide_banner", "-loglevel", "error", "-ss", timeText, "-i", input,
		"-frames:v", "1", "-q:v", "3", "-y", out}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ff, args...)
	proc.HideWindow(cmd)
	cmd.Stderr = &stderr
	err := cmd.Run()
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	j := s.snapJobs[job.ID]
	if j == nil {
		return
	}
	j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	if st, serr := os.Stat(out); err == nil && serr == nil && st.Size() > 0 {
		j.Status = "done"
		return
	}
	j.Status = "failed"
	tail := strings.TrimSpace(stderr.String())
	if len(tail) > 300 {
		tail = tail[len(tail)-300:]
	}
	if tail == "" {
		tail = "FFmpeg 没有产出文件"
	}
	j.Error = tail
}

func (s *Server) cleanupSnapJobsLocked() {
	for id, j := range s.snapJobs {
		if j.Status == "running" || j.FinishedAt == "" {
			continue
		}
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", j.FinishedAt, time.Local); err == nil {
			if time.Since(t) > 10*time.Minute {
				delete(s.snapJobs, id)
			}
		}
	}
}

func (s *Server) snapshotJobs(token string) []*snapshotJob {
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	s.cleanupSnapJobsLocked()
	out := make([]*snapshotJob, 0, len(s.snapJobs))
	for _, j := range s.snapJobs {
		if token == "" || j.Token == token {
			out = append(out, j)
		}
	}
	return out
}

func (s *Server) handleSnapshotDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
		Name  string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if !validToken(body.Token) || !validSnapshotName(body.Name) || !strings.HasPrefix(body.Name, body.Token+"_") {
		bad(w, "快照名不合法")
		return
	}
	p := filepath.Join(s.paths.Snapshots, body.Name)
	if !inside(s.paths.Snapshots, p) {
		bad(w, "快照名不合法")
		return
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		bad(w, err.Error())
		return
	}
	cm := s.readCoverMap()
	if cm[body.Token] == body.Name {
		delete(cm, body.Token)
		_ = s.writeCoverMap(cm)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSnapshotCover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
		Name  string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if !validToken(body.Token) || !validSnapshotName(body.Name) || !strings.HasPrefix(body.Name, body.Token+"_") {
		bad(w, "快照名不合法")
		return
	}
	if _, err := os.Stat(filepath.Join(s.paths.Snapshots, body.Name)); err != nil {
		bad(w, "快照不存在")
		return
	}
	if b, err := os.ReadFile(filepath.Join(s.paths.Snapshots, body.Name)); err == nil {
		_ = s.saveCover(body.Token, b)
	}
	cm := s.readCoverMap()
	cm[body.Token] = body.Name
	if err := s.writeCoverMap(cm); err != nil {
		bad(w, err.Error())
		return
	}
	s.Bump(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
