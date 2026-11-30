package extractor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const maxLineBytes = 8 << 20

var (
	ErrNotStarted = errors.New("extractor 未启动")
	ErrTimeout    = errors.New("extractor 调用超时")
)

// Host 管理一个 native extractor 子进程；stdin/stdout 一行一个 JSON-RPC。
type Host struct {
	Command string
	Args    []string
	Dir     string
	Env     []string

	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	reader  *bufio.Reader
	nextID  int64
	stderr  bytes.Buffer
	exited  bool
	lastErr error
}

func NewHost(command string, args []string, dir string) *Host {
	return &Host{Command: command, Args: args, Dir: dir}
}

func (h *Host) start() error {
	if h.cmd != nil && !h.exited {
		return nil
	}
	if strings.TrimSpace(h.Command) == "" {
		return errors.New("extractor command 为空")
	}
	cmd := exec.Command(h.Command, h.Args...)
	if h.Dir != "" {
		cmd.Dir = h.Dir
	}
	cmd.Env = append(os.Environ(), "REELKEEP_EXTRACTOR_PROTOCOL=1")
	cmd.Env = append(cmd.Env, h.Env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	h.stderr.Reset()
	cmd.Stderr = &h.stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return err
	}
	h.cmd = cmd
	h.stdin = stdin
	h.reader = bufio.NewReaderSize(stdout, 64<<10)
	h.exited = false
	h.lastErr = nil
	go func(c *exec.Cmd) {
		err := c.Wait()
		h.mu.Lock()
		if h.cmd == c {
			h.exited = true
			h.lastErr = err
			h.cmd = nil
			h.stdin = nil
			h.reader = nil
		}
		h.mu.Unlock()
	}(cmd)
	return nil
}

func (h *Host) Call(ctx context.Context, method string, params any, out any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.start(); err != nil {
		return err
	}
	h.nextID++
	id := h.nextID
	req := Request{ID: id, Method: method, Params: params}
	line, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if h.stdin == nil || h.reader == nil {
		return ErrNotStarted
	}
	if _, err := h.stdin.Write(append(line, '\n')); err != nil {
		h.killLocked()
		return fmt.Errorf("extractor 写入失败: %w", err)
	}
	type readResult struct {
		line []byte
		err  error
	}
	ch := make(chan readResult, 1)
	go func(r *bufio.Reader) {
		b, err := r.ReadBytes('\n')
		ch <- readResult{line: b, err: err}
	}(h.reader)
	select {
	case <-ctx.Done():
		h.killLocked()
		return ErrTimeout
	case rr := <-ch:
		if rr.err != nil {
			h.killLocked()
			if len(rr.line) > 0 {
				var resp Response
				if json.Unmarshal(rr.line, &resp) == nil && resp.Error != nil {
					return resp.Error
				}
			}
			return fmt.Errorf("extractor 读取失败: %w", rr.err)
		}
		if len(rr.line) > maxLineBytes {
			h.killLocked()
			return errors.New("extractor 响应超过 8MB")
		}
		var resp Response
		if err := json.Unmarshal(rr.line, &resp); err != nil {
			h.killLocked()
			return fmt.Errorf("extractor 响应不是合法 JSON: %w", err)
		}
		if resp.ID != id {
			return fmt.Errorf("extractor 响应 id=%d，期望 %d", resp.ID, id)
		}
		if resp.Error != nil {
			return resp.Error
		}
		if out != nil && len(resp.Result) > 0 {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("extractor result 解析失败: %w", err)
			}
		}
		return nil
	}
}

func (h *Host) Handshake(ctx context.Context) (Handshake, error) {
	var hs Handshake
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := h.Call(ctx, "handshake", map[string]any{"protocol": ProtocolVersion}, &hs)
	return hs, err
}

func (h *Host) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.killLocked()
}

func (h *Host) killLocked() {
	if h.stdin != nil {
		_ = h.stdin.Close()
	}
	if h.cmd != nil {
		_ = h.cmd.Process.Kill()
		h.exited = true
		h.cmd = nil
		h.stdin = nil
		h.reader = nil
	}
}

func (h *Host) Status() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cmd == nil || h.exited {
		if h.lastErr != nil {
			return "stopped: " + h.lastErr.Error()
		}
		return "stopped"
	}
	return "running"
}

func (h *Host) Stderr() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.TrimSpace(h.stderr.String())
}
