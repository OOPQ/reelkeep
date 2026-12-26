package download

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

var (
	ErrStreamNoTask = errors.New("下载任务尚未开始")
	ErrStreamFailed = errors.New("下载任务已失败")
	ErrStreamPaused = errors.New("下载已暂停")
)

// StreamSource describes a task that can be served while it is writing.
type StreamSource struct {
	Token      string
	Path       string
	Total      int64
	Done       bool
	Mode       string
	State      string
	Streamable bool
}

// StreamReader reads a growing .part file. Reads block until the requested
// bytes have been written, or the task fails/pauses.
type StreamReader struct {
	m      *Manager
	token  string
	ctx    context.Context
	f      *os.File
	path   string
	total  int64
	known  bool
	offset int64
}

func (m *Manager) findTask(token string) *Task {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tasks {
		if t.M.Token == token {
			return t
		}
	}
	return nil
}

func (m *Manager) StreamSource(token string) (StreamSource, error) {
	t := m.findTask(token)
	if t == nil {
		return StreamSource{}, ErrStreamNoTask
	}
	m.mu.Lock()
	state := t.M.State
	total := t.M.Total
	mode := t.M.Mode
	copyTask := &Task{M: t.M}
	m.mu.Unlock()
	final, part := m.pathsFor(copyTask)
	path := part
	done := false
	if state == "done" && m.st != nil {
		// 完成后工作文件已发布到 media/<source>@<展示名>.mp4，台账里是它的实际位置。
		if row, ok, _ := m.st.GetRow(t.M.Token); ok && strings.TrimSpace(row.FilePath) != "" {
			if st, err := os.Stat(row.FilePath); err == nil && !st.IsDir() {
				path = row.FilePath
				done = true
				if total <= 0 {
					total = st.Size()
				}
			}
		}
	}
	if !done {
		// 下载刚完成、状态或台账尚未回写时，成品可能已经发布到正式路径。
		if publish := m.publishPath(copyTask); publish != path {
			if st, err := os.Stat(publish); err == nil && !st.IsDir() && st.Size() > 0 {
				path = publish
				done = true
				if total <= 0 {
					total = st.Size()
				}
			}
		}
	}
	if st, err := os.Stat(final); err == nil && st.Size() > 0 && !done {
		path = final
		done = true
		if total <= 0 {
			total = st.Size()
		}
	}
	streamable := done || strings.EqualFold(mode, "hls")
	if !streamable {
		if _, err := os.Stat(path); err != nil {
			streamable = true
		} else {
			streamable = mp4Streamable(path)
		}
	}
	return StreamSource{Token: token, Path: path, Total: total, Done: done, Mode: mode, State: state, Streamable: streamable}, nil
}

// OpenStream opens a partial or final file. The returned size is 0 when the
// total length is not known yet (HLS); the HTTP layer then uses chunked output.
func (m *Manager) OpenStream(ctx context.Context, token string) (*StreamReader, int64, bool, error) {
	src, err := m.StreamSource(token)
	if err != nil {
		return nil, 0, false, err
	}
	if _, err := os.Stat(src.Path); err != nil {
		resolved, werr := m.waitForStreamFile(ctx, token, src.Path, 30*time.Second)
		if werr != nil {
			return nil, 0, false, werr
		}
		// 等待期间任务可能已完成并发布到正式路径，重新解析一次台账位置。
		if s, serr := m.StreamSource(token); serr == nil {
			src = s
		} else {
			src.Path = resolved
		}
	}
	// 发布重命名与路径解析之间可能还有毫秒级窗口，短暂重试几次。
	var f *os.File
	var openErr error
	for attempt := 0; ; attempt++ {
		if _, statErr := os.Stat(src.Path); statErr == nil {
			f, openErr = openSharedRead(src.Path)
			if openErr == nil {
				break
			}
		} else {
			openErr = statErr
		}
		if attempt >= 25 {
			return nil, 0, false, openErr
		}
		time.Sleep(20 * time.Millisecond)
		if s, serr := m.StreamSource(token); serr == nil {
			src = s
		}
	}
	known := src.Total > 0
	if src.Done {
		if st, err := f.Stat(); err == nil {
			src.Total = st.Size()
			known = src.Total > 0
		}
	}
	return &StreamReader{
		m: m, token: token, ctx: ctx, f: f, path: src.Path,
		total: src.Total, known: known,
	}, src.Total, known, nil
}

func (r *StreamReader) Close() error {
	if r.f != nil {
		return r.f.Close()
	}
	return nil
}

func (m *Manager) waitForStreamFile(ctx context.Context, token, path string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
		final := strings.TrimSuffix(path, ".part")
		if final != path {
			if _, err := os.Stat(final); err == nil {
				return final, nil
			}
		}
		// 完成后工作文件会发布到台账里的正式路径（media/<source>@<展示名>.mp4）。
		if src, serr := m.StreamSource(token); serr == nil && src.Path != path {
			if _, err := os.Stat(src.Path); err == nil {
				return src.Path, nil
			}
		}
		t := m.findTask(token)
		if t == nil {
			return "", ErrStreamNoTask
		}
		m.mu.Lock()
		state := t.M.State
		errText := t.M.Error
		m.mu.Unlock()
		switch state {
		case "failed", "dead", "cancelled":
			if errText == "" {
				errText = ErrStreamFailed.Error()
			}
			return "", errors.New(errText)
		case "paused":
			return "", ErrStreamPaused
		}
		if time.Now().After(deadline) {
			return "", errors.New("等待下载开始超时")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (r *StreamReader) Seek(offset int64, whence int) (int64, error) {
	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		next = r.offset + offset
	case io.SeekEnd:
		if !r.known {
			return r.offset, nil
		}
		next = r.total + offset
	default:
		return r.offset, errors.New("invalid seek")
	}
	if next < 0 {
		next = 0
	}
	if r.known && next > r.total {
		next = r.total
	}
	r.offset = next
	return next, nil
}

func (r *StreamReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.known && r.offset >= r.total {
		return 0, io.EOF
	}
	if err := r.waitFor(r.offset); err != nil {
		return 0, err
	}
	limit := len(p)
	if r.known {
		remain := r.total - r.offset
		if remain <= 0 {
			return 0, io.EOF
		}
		if int64(limit) > remain {
			limit = int(remain)
		}
	}
	n, err := r.f.ReadAt(p[:limit], r.offset)
	if n > 0 {
		r.offset += int64(n)
		return n, nil
	}
	if err == io.EOF {
		// The downloader may have renamed .part to the final file between the
		// availability check and ReadAt. Try the final file once.
		final := strings.TrimSuffix(r.path, ".part")
		if final != r.path {
			if f, ferr := openSharedRead(final); ferr == nil {
				_ = r.f.Close()
				r.f = f
				r.path = final
				if st, serr := f.Stat(); serr == nil {
					r.total, r.known = st.Size(), st.Size() > 0
				}
				return r.Read(p)
			}
		}
	}
	return n, err
}

func mp4Streamable(path string) bool {
	f, err := openSharedRead(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 2<<20)
	n, _ := io.ReadFull(f, buf)
	buf = buf[:n]
	off := 0
	for off+8 <= len(buf) {
		size := int64(binary.BigEndian.Uint32(buf[off : off+4]))
		typ := string(buf[off+4 : off+8])
		header := int64(8)
		if size == 1 {
			if off+16 > len(buf) {
				return true
			}
			size = int64(binary.BigEndian.Uint64(buf[off+8 : off+16]))
			header = 16
		}
		if typ == "moov" {
			return true
		}
		if typ == "mdat" {
			return false
		}
		if size < header {
			return true
		}
		if size == 0 || int64(off)+size > int64(len(buf)) {
			// The atom is not fully buffered yet. Do not block the user on a
			// partial header; the video element will fall back if needed.
			return true
		}
		off += int(size)
	}
	return true
}

func (r *StreamReader) waitFor(offset int64) error {
	delay := 80 * time.Millisecond
	for {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		available, state, errText := r.available()
		if available > offset {
			return nil
		}
		if state == "failed" || state == "dead" || state == "cancelled" {
			if errText == "" {
				errText = ErrStreamFailed.Error()
			}
			return errors.New(errText)
		}
		if state == "paused" {
			return ErrStreamPaused
		}
		timer := time.NewTimer(delay)
		select {
		case <-r.ctx.Done():
			timer.Stop()
			return r.ctx.Err()
		case <-timer.C:
		}
		if delay < 400*time.Millisecond {
			delay += 40 * time.Millisecond
		}
	}
}

func (r *StreamReader) available() (int64, string, string) {
	t := r.m.findTask(r.token)
	if t == nil {
		if st, err := os.Stat(r.path); err == nil {
			return st.Size(), "done", ""
		}
		return 0, "failed", ErrStreamNoTask.Error()
	}
	r.m.mu.Lock()
	state := t.M.State
	errText := t.M.Error
	total := t.M.Total
	r.m.mu.Unlock()
	if st, err := os.Stat(strings.TrimSuffix(r.path, ".part")); err == nil && st.Size() > 0 {
		if total <= 0 {
			total = st.Size()
		}
		return total, "done", ""
	}
	if st, err := os.Stat(r.path); err == nil {
		if pst, ok := loadParallelState(r.path); ok && len(pst.Segments) > 0 {
			for _, seg := range pst.Segments {
				if r.offset <= seg.End && r.offset >= seg.Start {
					available := seg.Start + seg.Done - 1
					if available < seg.Start-1 {
						available = seg.Start - 1
					}
					return available, state, errText
				}
			}
		}
		return st.Size(), state, errText
	}
	return 0, state, errText
}
