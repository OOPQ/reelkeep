package proc

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	ffmpegWindowsURL  = "https://github.com/eugeneware/ffmpeg-static/releases/download/b6.0/ffmpeg-win32-x64.gz"
	ffprobeWindowsURL = "https://github.com/eugeneware/ffmpeg-static/releases/download/b6.0/ffprobe-win32-x64.gz"
)

// ToolBinDir 返回应用自己的外部工具目录（ffmpeg / yt-dlp / czkawka 等）。
func ToolBinDir() string {
	if dir := strings.TrimSpace(os.Getenv("REELKEEP_TOOL_DIR")); dir != "" {
		return dir
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	name := "reelkeep"
	if runtime.GOOS == "windows" {
		name = "Reelkeep"
	}
	return filepath.Join(base, name, "bin")
}

// FFmpegBinDir 保留旧名字，等价于 ToolBinDir。
func FFmpegBinDir() string { return ToolBinDir() }

// InstallFFmpeg 下载 Windows 静态 ffmpeg + ffprobe 到应用工具目录。
// 视频查重需要 ffprobe，因此两者一起安装；macOS/Linux 返回包管理器提示。
func InstallFFmpeg(ctx context.Context, proxy string) (string, error) {
	return InstallFFmpegWithProgress(ctx, proxy, nil)
}

// ProgressFunc reports bytes and a short stage label during tool installation.
type ProgressFunc func(done, total int64, stage string)

// InstallFFmpegWithProgress is InstallFFmpeg with progress reporting.
func InstallFFmpegWithProgress(ctx context.Context, proxy string, progress ProgressFunc) (string, error) {
	if runtime.GOOS != "windows" {
		if runtime.GOOS == "darwin" {
			return "", errors.New("macOS 请先执行 brew install ffmpeg，或在设置里填写 ffmpeg 路径")
		}
		return "", errors.New("Linux 请先执行 sudo apt install ffmpeg，或在设置里填写 ffmpeg 路径")
	}
	dir := FFmpegBinDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	transport := &http.Transport{Proxy: http.ProxyFromEnvironment}
	if p := strings.TrimSpace(proxy); p == "" {
		proxy = systemProxy()
	}
	if p := strings.TrimSpace(proxy); p != "" {
		u, err := url.Parse(p)
		if err != nil {
			return "", errors.New("代理格式不正确")
		}
		transport.Proxy = http.ProxyURL(u)
	}
	client := &http.Client{Transport: transport, Timeout: 15 * time.Minute}

	for _, item := range []struct {
		url  string
		name string
	}{
		{ffmpegWindowsURL, "ffmpeg.exe"},
		{ffprobeWindowsURL, "ffprobe.exe"},
	} {
		target := filepath.Join(dir, item.name)
		if err := downloadGunzip(ctx, client, item.url, target, progress, item.name); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "ffmpeg.exe"), nil
}

func downloadGunzip(ctx context.Context, client *http.Client, rawURL, target string, progress ProgressFunc, stage string) error {
	tmp, err := os.CreateTemp("", "reelkeep-ffmpeg-*.gz")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		_ = tmp.Close()
		return err
	}
	req.Header.Set("User-Agent", "Reelkeep/ffmpeg-installer")
	resp, err := client.Do(req)
	if err != nil {
		_ = tmp.Close()
		return fmt.Errorf("下载 FFmpeg 组件失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = tmp.Close()
		return fmt.Errorf("下载 FFmpeg 组件失败: HTTP %d", resp.StatusCode)
	}
	body := io.Reader(resp.Body)
	if progress != nil {
		progress(0, resp.ContentLength, stage)
		body = &progressReader{reader: resp.Body, total: resp.ContentLength, progress: progress, stage: stage}
	}
	if _, err := io.Copy(tmp, io.LimitReader(body, 256<<20)); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入 FFmpeg 安装包失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	in, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer in.Close()
	gz, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf("FFmpeg 安装包损坏: %w", err)
	}
	defer gz.Close()
	out, err := os.OpenFile(target+".part", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, io.LimitReader(gz, 256<<20))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target + ".part")
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target + ".part")
		return closeErr
	}
	return os.Rename(target+".part", target)
}

type progressReader struct {
	reader   io.Reader
	done     int64
	total    int64
	progress ProgressFunc
	stage    string
}

func (r *progressReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.done += int64(n)
		r.progress(r.done, r.total, r.stage)
	}
	return n, err
}
