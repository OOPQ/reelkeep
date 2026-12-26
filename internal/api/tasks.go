package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	taskpkg "github.com/OOPQ/reelkeep/internal/task"
)

const recentFinishedWindow = 10 * time.Minute

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	activeOnly, kindFilter, limit := taskQuery(r)
	tasks, active := s.taskSnapshot(activeOnly, kindFilter, limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"generatedAt": time.Now().Format("2006-01-02 15:04:05"),
		"active":      active,
		"tasks":       tasks,
	})
}

func taskQuery(r *http.Request) (bool, map[string]bool, int) {
	activeOnly := r.URL.Query().Get("active") == "1"
	limit := 50
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = v
	}
	if limit > 200 {
		limit = 200
	}
	kindFilter := map[string]bool{}
	for _, k := range strings.Split(r.URL.Query().Get("kind"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			kindFilter[k] = true
		}
	}
	return activeOnly, kindFilter, limit
}

func (s *Server) taskSnapshot(activeOnly bool, kindFilter map[string]bool, limit int) ([]taskpkg.Task, int) {
	all := s.collectTasks()
	now := time.Now()
	active := 0
	out := make([]taskpkg.Task, 0, len(all))
	for _, t := range all {
		if len(kindFilter) > 0 && !kindFilter[t.Kind] {
			continue
		}
		if taskpkg.IsActive(t.State) {
			active++
		}
		if activeOnly && !taskpkg.IsActive(t.State) {
			continue
		}
		if !activeOnly && !taskpkg.IsActive(t.State) {
			if t.State == taskpkg.StatePaused || t.FinishedAt == "" || now.Sub(parseTaskTime(t.FinishedAt)) > recentFinishedWindow {
				continue
			}
		}
		out = append(out, t)
	}
	taskpkg.ByPriority(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, active
}

// handleTaskEvents 是任务中心的 SSE 通道；只在快照变化时推送。
func (s *Server) handleTaskEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		internalError(w, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	activeOnly, kindFilter, limit := taskQuery(r)
	send := func() bool {
		tasks, active := s.taskSnapshot(activeOnly, kindFilter, limit)
		payload, err := json.Marshal(map[string]any{
			"ok": true, "generatedAt": time.Now().Format("2006-01-02 15:04:05"),
			"active": active, "tasks": tasks,
		})
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: tasks\ndata: %s\n\n", payload); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	last := ""
	current := func() string {
		tasks, active := s.taskSnapshot(activeOnly, kindFilter, limit)
		b, _ := json.Marshal(map[string]any{"active": active, "tasks": tasks})
		return string(b)
	}
	if !send() {
		return
	}
	last = current()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			next := current()
			if next == last {
				continue
			}
			last = next
			if !send() {
				return
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) collectTasks() []taskpkg.Task {
	tasks := make([]taskpkg.Task, 0, 8)
	tasks = append(tasks, s.scrapeTask()...)
	tasks = append(tasks, s.chartTask()...)
	tasks = append(tasks, s.dedupeTask()...)
	tasks = append(tasks, s.transcodeTask()...)
	tasks = append(tasks, s.layoutTask()...)
	tasks = append(tasks, s.downloadTasks()...)
	tasks = append(tasks, s.toolsTask()...)
	return tasks
}

func (s *Server) scrapeTask() []taskpkg.Task {
	s.jobMu.Lock()
	j := s.job
	s.jobMu.Unlock()
	if j == nil {
		return nil
	}
	j.mu.Lock()
	running := j.Running
	phase, errText := j.Phase, j.Err
	done, total, failed := j.Done, j.Total, j.Failed
	started, finished := formatTaskTime(j.Started), formatTaskTime(j.Finished)
	source, rank := j.Source, j.Rank
	j.mu.Unlock()

	state := taskpkg.StateSucceeded
	if running {
		state = taskpkg.StateRunning
	} else if errText != "" {
		state = taskpkg.StateFailed
	}
	title := "榜单抓取"
	if rank == "url" {
		title = "链接抓取"
	}
	t := taskpkg.Task{
		ID: "scrape:current", Kind: "scrape", Title: title, Phase: phase, State: state,
		Progress: newProgress(done, total, running && total <= 0),
		Error:    errText, StartedAt: started, FinishedAt: finished,
		ElapsedSeconds: elapsedSeconds(started, finished),
		Href:           "/inbox",
		Meta:           map[string]any{"source": source, "rank": rank, "failed": failed},
	}
	if running {
		t.Actions = []taskpkg.Action{{ID: "cancel", Label: "中断抓取", Method: "POST", Endpoint: "/api/job/cancel", Danger: true}}
	}
	t.Subtitle = joinSubtitle(source, rank, progressLabel(done, total))
	return []taskpkg.Task{t}
}

func (s *Server) chartTask() []taskpkg.Task {
	j := s.chartJobInfo()
	if j == nil {
		return nil
	}
	state := taskpkg.StateSucceeded
	if j.Running {
		state = taskpkg.StateRunning
	} else if j.Error != "" {
		state = taskpkg.StateFailed
	}
	done, total := j.Done, j.Total
	if j.Phase == "covers" {
		done, total = j.CoversDone, j.CoversTotal
	}
	t := taskpkg.Task{
		ID: "chart:current", Kind: "chart", Title: "抓取榜单 · " + firstNonEmpty(j.ChartName, j.ChartID),
		Phase: j.Phase, State: state, Progress: newProgress(done, total, j.Running && total <= 0),
		Error: j.Error, StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
		ElapsedSeconds: elapsedSeconds(j.StartedAt, j.FinishedAt), Href: "/charts",
		Meta: map[string]any{"chartId": j.ChartID, "coversFailed": j.CoversFailed},
	}
	t.Subtitle = progressLabel(done, total)
	return []taskpkg.Task{t}
}

func (s *Server) dedupeTask() []taskpkg.Task {
	s.dedupeMu.Lock()
	j := s.dedupeJob
	if j == nil {
		s.dedupeMu.Unlock()
		return nil
	}
	running, phase, errText := j.Running, j.Phase, j.Error
	started, finished := j.StartedAt, j.FinishedAt
	s.dedupeMu.Unlock()

	state := taskpkg.StateSucceeded
	switch {
	case running:
		state = taskpkg.StateRunning
	case errText == "已取消":
		state = taskpkg.StateCancelled
	case errText != "":
		state = taskpkg.StateFailed
	}
	t := taskpkg.Task{
		ID: "dedupe:current", Kind: "dedupe", Title: "查重扫描", Phase: phase, State: state,
		Progress: taskpkg.Progress{Indeterminate: running}, Error: errText,
		StartedAt: started, FinishedAt: finished, ElapsedSeconds: elapsedSeconds(started, finished),
		Href: "/maintenance?tab=dedupe",
	}
	if running {
		t.Actions = []taskpkg.Action{{ID: "cancel", Label: "取消查重", Method: "POST", Endpoint: "/api/dedupe/cancel", Danger: true}}
	}
	return []taskpkg.Task{t}
}

func (s *Server) transcodeTask() []taskpkg.Task {
	s.transcodeMu.Lock()
	if s.transcode == nil {
		s.transcodeMu.Unlock()
		return nil
	}
	j := *s.transcode
	j.Tokens = append([]string(nil), s.transcode.Tokens...)
	s.transcodeMu.Unlock()

	state := taskpkg.StateSucceeded
	switch {
	case j.Running:
		state = taskpkg.StateRunning
	case j.State == "cancelled" || j.State == "cancelling":
		state = taskpkg.StateCancelled
	case j.State == "failed":
		state = taskpkg.StateFailed
	}
	percentDone := 0
	if j.Total > 0 {
		percentDone = j.Done
	}
	progress := taskpkg.Progress{
		Done: percentDone, Total: j.Total, Indeterminate: j.Running && j.Total <= 0,
	}
	if j.Total > 0 {
		progress.Percent = taskpkg.Percent(j.Done, j.Total)
		if j.Running {
			progress.Percent = (float64(j.Done) + j.Progress/100) / float64(j.Total) * 100
			if progress.Percent > 99.5 {
				progress.Percent = 99.5
			}
		}
	} else if !j.Running {
		progress.Percent = 100
	}
	t := taskpkg.Task{
		ID: "transcode:current", Kind: "transcode", Title: "压缩 / 转码 · " + transcodePresetLabel(j.Preset),
		Phase: j.State, State: state, Progress: progress, Error: j.Error,
		StartedAt: j.StartedAt, FinishedAt: j.FinishedAt, ElapsedSeconds: elapsedSeconds(j.StartedAt, j.FinishedAt),
		Href: "/maintenance?tab=transcode",
		Meta: map[string]any{"preset": j.Preset, "currentToken": j.Current, "speed": j.Speed},
	}
	if j.Running {
		t.Actions = []taskpkg.Action{{ID: "cancel", Label: "取消压缩", Method: "POST", Endpoint: "/api/maintenance/transcode/cancel", Danger: true}}
	}
	t.Subtitle = joinSubtitle(transcodePresetLabel(j.Preset), progressLabel(j.Done, j.Total))
	return []taskpkg.Task{t}
}

// layoutTask 把媒体布局迁移日志投影为任务中心条目；状态只读日志，不另存一份。
func (s *Server) layoutTask() []taskpkg.Task {
	j, err := s.loadMediaLayoutJournal()
	if err != nil || j == nil || j.State == "rolled_back" {
		return nil
	}
	total := len(j.Items) + len(j.Parts)
	done := 0
	for _, it := range j.Items {
		if it.State == "committed" || it.State == "skipped" || it.State == "rolled_back" {
			done++
		}
	}
	for _, p := range j.Parts {
		if p.State == "moved" || p.State == "skipped" || p.State == "rolled_back" {
			done++
		}
	}
	state := taskpkg.StateSucceeded
	phase := "已完成"
	errText := ""
	switch j.State {
	case "running":
		state, phase = taskpkg.StateRunning, "迁移中"
	case "failed":
		state, phase = taskpkg.StateFailed, "有阻断项"
		errText = "部分文件未迁移或需要处理，可在「维护中心 → 检查与清理 → 文件布局」查看并继续"
	default:
		phase = "已完成"
	}
	progress := taskpkg.Progress{Done: done, Total: total}
	if total > 0 {
		progress.Percent = taskpkg.Percent(done, total)
	}
	t := taskpkg.Task{
		ID: "layout:current", Kind: "layout", Title: "媒体文件布局迁移", Phase: phase, State: state,
		Progress: progress, Error: errText,
		StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
		ElapsedSeconds: elapsedSeconds(j.StartedAt, j.FinishedAt),
		Href:           "/maintenance?tab=health",
		Subtitle:       progressLabel(done, total),
	}
	if j.State == "failed" {
		t.Actions = []taskpkg.Action{{ID: "retry", Label: "继续迁移", Method: "POST", Endpoint: "/api/maintenance/layout/apply"}}
	}
	return []taskpkg.Task{t}
}

func (s *Server) toolsTask() []taskpkg.Task {
	if s.tools == nil {
		return nil
	}
	s.tools.mu.Lock()
	j := s.tools.job
	tools := append([]string(nil), j.Tools...)
	s.tools.mu.Unlock()
	if !j.Running && j.FinishedAt == "" {
		return nil
	}
	state := taskpkg.StateSucceeded
	if j.Running {
		state = taskpkg.StateRunning
	} else if j.Error != "" {
		state = taskpkg.StateFailed
	}
	t := taskpkg.Task{
		ID: "tools:current", Kind: "tools", Title: "安装外部工具", Phase: j.Stage, State: state,
		Progress: newProgress(int(j.Done), int(j.Total), j.Running && j.Total <= 0),
		Error:    j.Error, StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
		ElapsedSeconds: elapsedSeconds(j.StartedAt, j.FinishedAt), Href: "/maintenance?tab=tools",
		Meta: map[string]any{"tools": tools},
	}
	if j.Running {
		t.Actions = []taskpkg.Action{{ID: "cancel", Label: "取消安装", Method: "POST", Endpoint: "/api/tools/cancel", Danger: true}}
	}
	t.Subtitle = strings.Join(tools, " / ")
	return []taskpkg.Task{t}
}

func (s *Server) downloadTasks() []taskpkg.Task {
	info := s.downloadInfo()
	tasks := make([]taskpkg.Task, 0, 4)
	for _, item := range info.Items {
		if item.State != "downloading" && item.State != "paused" {
			continue
		}
		state := taskpkg.StateRunning
		if item.State == "paused" {
			state = taskpkg.StatePaused
		}
		total := item.Total
		progress := taskpkg.Progress{
			Bytes: item.Bytes, TotalBytes: total, Speed: item.Speed,
			Indeterminate: item.State == "downloading" && total <= 0,
		}
		if total > 0 {
			progress.Percent = float64(item.Bytes) / float64(total) * 100
			if progress.Percent > 100 {
				progress.Percent = 100
			}
		}
		t := taskpkg.Task{
			ID: "download:" + item.Token, Kind: "download",
			Title: firstNonEmpty(item.Title, item.Token), Phase: item.State, State: state,
			Progress: progress, StartedAt: item.AddedAt, Href: "/queue?tab=active",
			Meta: map[string]any{"token": item.Token, "state": item.State, "speed": item.Speed},
			Actions: []taskpkg.Action{
				{ID: "cancel", Label: "中断下载", Method: "POST", Endpoint: "/api/download/cancel", Body: map[string]any{"tokens": []string{item.Token}}, Danger: true},
			},
		}
		if item.State == "paused" {
			t.Actions = append([]taskpkg.Action{{ID: "resume", Label: "继续下载", Method: "POST", Endpoint: "/api/download/pause", Body: map[string]any{"on": false, "tokens": []string{item.Token}}}}, t.Actions...)
		} else {
			t.Actions = append([]taskpkg.Action{{ID: "pause", Label: "暂停下载", Method: "POST", Endpoint: "/api/download/pause", Body: map[string]any{"on": true, "tokens": []string{item.Token}}}}, t.Actions...)
		}
		tasks = append(tasks, t)
	}
	return tasks
}

func newProgress(done, total int, indeterminate bool) taskpkg.Progress {
	return taskpkg.Progress{Done: done, Total: total, Percent: taskpkg.Percent(done, total), Indeterminate: indeterminate}
}

func progressLabel(done, total int) string {
	if total <= 0 {
		return ""
	}
	return strconv.Itoa(done) + "/" + strconv.Itoa(total)
}

func joinSubtitle(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func transcodePresetLabel(id string) string {
	for _, p := range transcodePresets {
		if p.ID == id {
			return p.Label
		}
	}
	return firstNonEmpty(id, "转码")
}

func formatTaskTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func parseTaskTime(v string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

func elapsedSeconds(start, finish string) float64 {
	from := parseTaskTime(start)
	if from.IsZero() {
		return 0
	}
	to := time.Now()
	if finish != "" {
		if t := parseTaskTime(finish); !t.IsZero() {
			to = t
		}
	}
	if to.Before(from) {
		return 0
	}
	return math.Round(to.Sub(from).Seconds()*10) / 10
}
