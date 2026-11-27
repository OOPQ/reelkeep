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

type Kind string

const (
	KindExact Kind = "exact"
	KindImage Kind = "image"
	KindVideo Kind = "video"
)

// Entry 是 Czkawka JSON 里的文件项。不同工具只填其中一部分字段。
type Entry struct {
	Path         string  `json:"path"`
	Size         int64   `json:"size"`
	ModifiedDate uint64  `json:"modified_date"`
	Width        *int    `json:"width"`
	Height       *int    `json:"height"`
	Duration     float64 `json:"duration"`
	Bitrate      uint64  `json:"bitrate"`
	Codec        string  `json:"codec"`
	FPS          float64 `json:"fps"`
	Error        string  `json:"error"`
}

type RawGroup struct {
	Kind    Kind
	Entries []Entry
}

type Runner struct {
	Path      string
	FFmpegDir string
	Threads   int
	WorkDir   string
	// Sensitivity: strict / standard / loose；空值按 standard。
	Sensitivity string
}

type sensitivityParams struct {
	imageDifference   string
	videoTolerance    string
	durationTolerance string
	minWindows        string
	subclipMatch      string
}

func sensitivityFor(value string) sensitivityParams {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "strict":
		return sensitivityParams{"2", "5", "5", "0.8", "0.7"}
	case "loose":
		return sensitivityParams{"10", "15", "35", "0.45", "0.35"}
	default:
		return sensitivityParams{"5", "10", "20", "0.6", "0.5"}
	}
}

func Detect(explicit string) (string, string, error) {
	var candidates []string
	if p := strings.TrimSpace(explicit); p != "" {
		candidates = append(candidates, p)
	}
	for _, name := range []string{"czkawka_cli", "czkawka_cli.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			candidates = append(candidates, p)
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "czkawka_cli.exe"),
			filepath.Join(dir, "czkawka_cli"),
			filepath.Join(dir, "tools", "czkawka_cli.exe"),
			filepath.Join(dir, "tools", "czkawka_cli"),
		)
	}
	seen := map[string]bool{}
	for _, p := range candidates {
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		if st, err := os.Stat(abs); err != nil || st.IsDir() {
			continue
		}
		return abs, version(abs), nil
	}
	return "", "", errors.New("未找到 czkawka_cli，请先安装 Czkawka CLI，或在设置里填写路径")
}

func version(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(out))
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	return strings.TrimSpace(line)
}

func (r Runner) Scan(ctx context.Context, kind Kind, dir string) ([]RawGroup, error) {
	if strings.TrimSpace(r.Path) == "" {
		return nil, errors.New("Czkawka CLI 路径为空")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("扫描目录不存在: %s", dir)
	}
	if r.WorkDir == "" {
		r.WorkDir = os.TempDir()
	}
	if err := os.MkdirAll(r.WorkDir, 0o755); err != nil {
		return nil, err
	}
	outPath := filepath.Join(r.WorkDir, fmt.Sprintf("dedupe-%s-%d.json", kind, time.Now().UnixNano()))
	defer os.Remove(outPath)

	args := []string{string(kind), "-d", dir, "-p", outPath, "-N", "-M", "-W"}
	if kind == KindExact {
		args[0] = "dup"
	}
	threads := r.Threads
	if threads <= 0 {
		threads = 2
	}
	args = append(args, "-T", fmt.Sprint(threads))
	params := sensitivityFor(r.Sensitivity)
	switch kind {
	case KindExact:
		args = append(args, "-x", "VIDEO")
	case KindImage:
		args = append(args, "-x", "IMAGE", "-s", params.imageDifference, "-c", "16")
	case KindVideo:
		args = append(args,
			"-x", "VIDEO",
			"-t", params.videoTolerance,
			"-A", "10",
			"-U", "15",
			"--window-count", "5",
			"--duration-tolerance-pct", params.durationTolerance,
			"--min-matching-windows", params.minWindows,
			// 片段包含默认开启；阈值随灵敏度变化。
			"--subclip-min-match", params.subclipMatch,
		)
	default:
		return nil, fmt.Errorf("未知查重类型: %s", kind)
	}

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
			return nil, fmt.Errorf("czkawka %s 失败: %s", kind, msg)
		}
	}
	b, readErr := os.ReadFile(outPath)
	if readErr != nil {
		if os.IsNotExist(readErr) {
			return nil, nil
		}
		return nil, readErr
	}
	groups, parseErr := Parse(b)
	if parseErr != nil {
		return nil, fmt.Errorf("解析 czkawka %s 结果: %w", kind, parseErr)
	}
	for i := range groups {
		groups[i].Kind = kind
	}
	return groups, nil
}

// Parse 解析 Czkawka 的 JSON：相似图片/视频是「组数组」，
// 完全重复文件则是按大小分桶的「对象 → 组数组」，两种都要兼容。
func Parse(data []byte) ([]RawGroup, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var raw [][]Entry
	if err := json.Unmarshal(data, &raw); err != nil {
		var bySize map[string][][]Entry
		if err2 := json.Unmarshal(data, &bySize); err2 != nil {
			return nil, err
		}
		for _, groups := range bySize {
			raw = append(raw, groups...)
		}
	}
	out := make([]RawGroup, 0, len(raw))
	for _, entries := range raw {
		clean := make([]Entry, 0, len(entries))
		for _, e := range entries {
			if strings.TrimSpace(e.Path) == "" || e.Error != "" {
				continue
			}
			clean = append(clean, e)
		}
		if len(clean) >= 2 {
			out = append(out, RawGroup{Entries: clean})
		}
	}
	return out, nil
}
