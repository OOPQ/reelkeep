package proc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Version returns the first line of `ffmpeg -version`, reduced to the version
// token when possible.
func Version(ctx context.Context, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("ffmpeg 路径为空")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	fields := strings.Fields(line)
	if len(fields) >= 3 && (strings.EqualFold(fields[0], "ffmpeg") || strings.EqualFold(fields[0], "ffprobe")) {
		return fields[2], nil
	}
	if line == "" {
		return "", fmt.Errorf("ffmpeg 没有返回版本号")
	}
	return line, nil
}

// FindFFprobe looks next to the resolved ffmpeg first, then follows the same
// lookup order as FindFFmpeg.
func FindFFprobe(ffmpegPath string) string {
	name := "ffprobe"
	if runtime.GOOS == "windows" {
		name = "ffprobe.exe"
	}
	if p := strings.TrimSpace(ffmpegPath); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			candidate := filepath.Join(filepath.Dir(p), name)
			if isFile(candidate) {
				return candidate
			}
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, p := range candidatesFor(name) {
		if isFile(p) {
			return p
		}
	}
	return ""
}

func candidatesFor(name string) []string {
	var out []string
	out = append(out, filepath.Join(ToolBinDir(), name))
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		out = append(out,
			filepath.Join(dir, name),
			filepath.Join(dir, "bin", name),
			filepath.Join(dir, "ffmpeg", name),
			filepath.Join(dir, "ffmpeg", "bin", name),
			filepath.Join(dir, "tools", name),
		)
	}
	for _, env := range []string{"LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
		if base := os.Getenv(env); base != "" {
			out = append(out,
				filepath.Join(base, "ffmpeg", "bin", name),
				filepath.Join(base, "ffmpeg", name),
				filepath.Join(base, "Programs", "ffmpeg", "bin", name),
			)
		}
	}
	if runtime.GOOS == "windows" {
		out = append(out,
			`C:\ffmpeg\bin\ffprobe.exe`,
			`C:\ffmpeg\ffprobe.exe`,
			`D:\ffmpeg\bin\ffprobe.exe`,
		)
	}
	return out
}
