package dedupe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type BrokenFile struct {
	Path   string            `json:"path"`
	Size   int64             `json:"size"`
	Error  string            `json:"error,omitempty"`
	Errors map[string]string `json:"errors,omitempty"`
}

func (b BrokenFile) Detail() string {
	if b.Error != "" {
		return b.Error
	}
	for _, v := range b.Errors {
		if v != "" {
			return v
		}
	}
	return ""
}

type BadExtension struct {
	Path          string `json:"path"`
	Size          int64  `json:"size"`
	CurrentExt    string `json:"current_extension"`
	ProperExt     string `json:"proper_extension"`
	ProperExtDesc string `json:"proper_extensions_group"`
}

func (r Runner) runHealthJSON(ctx context.Context, tool, dir string, extra ...string) ([]byte, error) {
	if strings.TrimSpace(r.Path) == "" {
		return nil, errors.New("Czkawka CLI 路径为空")
	}
	if r.WorkDir == "" {
		r.WorkDir = os.TempDir()
	}
	if err := os.MkdirAll(r.WorkDir, 0o755); err != nil {
		return nil, err
	}
	outPath := filepath.Join(r.WorkDir, fmt.Sprintf("health-%s-%d.json", tool, time.Now().UnixNano()))
	defer os.Remove(outPath)
	args := []string{tool, "-d", dir, "-p", outPath, "-N", "-M", "-W"}
	threads := r.Threads
	if threads <= 0 {
		threads = 2
	}
	args = append(args, "-T", fmt.Sprint(threads))
	args = append(args, extra...)
	cmd := exec.CommandContext(ctx, r.Path, args...)
	hideWindow(cmd)
	if r.FFmpegDir != "" {
		sep := ":"
		if runtime.GOOS == "windows" {
			sep = ";"
		}
		env := make([]string, 0, len(os.Environ())+1)
		for _, e := range os.Environ() {
			if strings.HasPrefix(strings.ToUpper(e), "PATH=") {
				continue
			}
			env = append(env, e)
		}
		env = append(env, "PATH="+r.FFmpegDir+sep+os.Getenv("PATH"))
		cmd.Env = env
	}
	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || (exitErr.ExitCode() != 0 && exitErr.ExitCode() != 11) {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			if len(msg) > 600 {
				msg = msg[len(msg)-600:]
			}
			return nil, fmt.Errorf("czkawka %s 失败: %s", tool, msg)
		}
	}
	return os.ReadFile(outPath)
}

func (r Runner) Broken(ctx context.Context, dir string) ([]BrokenFile, error) {
	b, err := r.runHealthJSON(ctx, "broken", dir, "-x", "VIDEO", "-c", "VIDEO_FFPROBE")
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	var out []BrokenFile
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r Runner) BadExtensions(ctx context.Context, dir string) ([]BadExtension, error) {
	// 不限制 -x：错误扩展名的文件本来就可能不在 VIDEO 白名单里。
	b, err := r.runHealthJSON(ctx, "ext", dir)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	var out []BadExtension
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}
