package api

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

// LogEntry 是一条界面日志；Time/Kind/Message 保持旧字段，其余为结构化追加。
type LogEntry struct {
	Time      string         `json:"time"`
	At        string         `json:"at"`
	Level     string         `json:"level"`
	Kind      string         `json:"kind"`
	Message   string         `json:"message"`
	RequestID string         `json:"requestId,omitempty"`
	Fields    map[string]any `json:"fields,omitempty"`
}

// Log 是最近 500 条内存日志；可选追加 JSONL 文件。
type Log struct {
	mu      sync.Mutex
	entries []LogEntry
	file    string
}

// Add 兼容旧调用：kind 里含 error/warn 时推断级别。
func (l *Log) Add(kind, msg string) {
	l.AddEntry(LogEntry{Kind: kind, Message: msg})
}

func (l *Log) AddEntry(e LogEntry) {
	now := time.Now()
	if e.Time == "" {
		e.Time = now.Format("15:04:05")
	}
	if e.At == "" {
		e.At = now.Format(time.RFC3339)
	}
	if e.Level == "" {
		e.Level = levelForKind(e.Kind)
	}
	switch strings.ToLower(e.Level) {
	case "warning":
		e.Level = "warn"
	case "fatal", "panic":
		e.Level = "error"
	default:
		e.Level = strings.ToLower(e.Level)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, e)
	if len(l.entries) > 500 {
		l.entries = append([]LogEntry(nil), l.entries[len(l.entries)-500:]...)
	}
	if l.file != "" {
		l.appendLocked(e)
	}
}

func levelForKind(kind string) string {
	k := strings.ToLower(kind)
	switch {
	case strings.Contains(k, "error"), strings.Contains(k, "panic"), strings.Contains(k, "failed"):
		return "error"
	case strings.Contains(k, "warn"), strings.Contains(k, "slow"):
		return "warn"
	default:
		return "info"
	}
}

func (l *Log) SetFile(path string) {
	l.mu.Lock()
	l.file = path
	l.mu.Unlock()
}

func (l *Log) appendLocked(e LogEntry) {
	if info, err := os.Stat(l.file); err == nil && info.Size() > 2<<20 {
		_ = os.Rename(l.file, l.file+".1")
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	f, err := os.OpenFile(l.file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

func (l *Log) Last(n int) []LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n <= 0 || n > len(l.entries) {
		n = len(l.entries)
	}
	out := make([]LogEntry, n)
	copy(out, l.entries[len(l.entries)-n:])
	return out
}

func (l *Log) Query(level, kind string, limit int, since time.Time) []LogEntry {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	level = strings.ToLower(strings.TrimSpace(level))
	kind = strings.ToLower(strings.TrimSpace(kind))
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]LogEntry, 0, limit)
	for i := len(l.entries) - 1; i >= 0 && len(out) < limit; i-- {
		e := l.entries[i]
		if level != "" && strings.ToLower(e.Level) != level {
			continue
		}
		if kind != "" && !strings.Contains(strings.ToLower(e.Kind), kind) {
			continue
		}
		if !since.IsZero() {
			if t, err := time.Parse(time.RFC3339, e.At); err != nil || t.Before(since) {
				continue
			}
		}
		out = append(out, e)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}
