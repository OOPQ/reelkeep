// Package task 定义任务中心消费的统一读模型。
//
// 它不是执行器：抓取、转码、查重等任务仍由各自的后台 goroutine 管理。
// api 层在请求时把现有 job 投影成 Task，避免出现第二份需要同步的状态。
package task

import "sort"

type State string

const (
	StateQueued    State = "queued"
	StateRunning   State = "running"
	StatePaused    State = "paused"
	StateSucceeded State = "succeeded"
	StateFailed    State = "failed"
	StateCancelled State = "cancelled"
)

type Progress struct {
	Done          int     `json:"done"`
	Total         int     `json:"total"`
	Percent       float64 `json:"percent"`
	Indeterminate bool    `json:"indeterminate"`
	Bytes         int64   `json:"bytes,omitempty"`
	TotalBytes    int64   `json:"totalBytes,omitempty"`
	Speed         int64   `json:"speed,omitempty"`
}

type Action struct {
	ID       string         `json:"id"`
	Label    string         `json:"label"`
	Method   string         `json:"method"`
	Endpoint string         `json:"endpoint"`
	Body     map[string]any `json:"body,omitempty"`
	Danger   bool           `json:"danger,omitempty"`
}

type Task struct {
	ID             string         `json:"id"`
	Kind           string         `json:"kind"`
	Title          string         `json:"title"`
	Subtitle       string         `json:"subtitle,omitempty"`
	Phase          string         `json:"phase,omitempty"`
	State          State          `json:"state"`
	Progress       Progress       `json:"progress"`
	Error          string         `json:"error,omitempty"`
	StartedAt      string         `json:"startedAt,omitempty"`
	FinishedAt     string         `json:"finishedAt,omitempty"`
	ElapsedSeconds float64        `json:"elapsedSeconds,omitempty"`
	Actions        []Action       `json:"actions,omitempty"`
	Href           string         `json:"href,omitempty"`
	Meta           map[string]any `json:"meta,omitempty"`
}

// Percent 返回 0–100 的整数进度；没有总数时返回 0，由调用方标记 indeterminate。
func Percent(done, total int) float64 {
	if total <= 0 {
		return 0
	}
	p := float64(done) / float64(total) * 100
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// ByPriority 把运行中的任务排前面，同状态按开始时间倒序，最后用 id 稳定排序。
func ByPriority(tasks []Task) {
	rank := func(s State) int {
		switch s {
		case StateRunning:
			return 0
		case StateQueued:
			return 1
		case StatePaused:
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		ri, rj := rank(tasks[i].State), rank(tasks[j].State)
		if ri != rj {
			return ri < rj
		}
		if tasks[i].StartedAt != tasks[j].StartedAt {
			return tasks[i].StartedAt > tasks[j].StartedAt
		}
		return tasks[i].ID < tasks[j].ID
	})
}

// IsActive 判断任务是否应出现在 active=1 的结果里。
func IsActive(s State) bool {
	return s == StateRunning || s == StateQueued
}
