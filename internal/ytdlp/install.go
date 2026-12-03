package ytdlp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/proc"
)

const releaseAPI = "https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest"
const nightlyReleaseAPI = "https://api.github.com/repos/yt-dlp/yt-dlp-nightly-builds/releases/latest"

type ghAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

// ProgressFunc reports download bytes during installation.
type ProgressFunc func(done, total int64, stage string)

// Install 安装默认频道（nightly）到 Reelkeep 工具目录。
func Install(ctx context.Context, proxy string) (string, error) {
	return InstallWithProgress(ctx, proxy, nil)
}

// InstallWithProgress 安装默认频道（nightly）。
func InstallWithProgress(ctx context.Context, proxy string, progress ProgressFunc) (string, error) {
	return InstallChannelWithProgress(ctx, proxy, "nightly", progress)
}

// InstallChannelWithProgress 按 channel 安装 yt-dlp；空值默认 nightly。
func InstallChannelWithProgress(ctx context.Context, proxy, channel string, progress ProgressFunc) (string, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel == "" {
		channel = "nightly"
	}
	if channel != "stable" && channel != "nightly" {
		return "", fmt.Errorf("不支持的 yt-dlp 更新通道: %s", channel)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	debug := func(format string, args ...any) {
		if os.Getenv("REELKEEP_YTDLP_DEBUG") != "" {
			log.Printf("[ytdlp] "+format, args...)
		}
	}

	client, err := proxyClient(proxy)
	if err != nil {
		return "", err
	}
	debug("查询 GitHub Release（%s）", channel)
	releaseURL := releaseAPI
	if channel == "nightly" {
		releaseURL = nightlyReleaseAPI
	}
	rel, err := fetchRelease(ctx, client, releaseURL)
	if err != nil {
		return "", err
	}
	debug("Release %s，资源 %d 个", rel.TagName, len(rel.Assets))
	assetName, localName := platformAsset()
	var target, sums *ghAsset
	for i := range rel.Assets {
		switch rel.Assets[i].Name {
		case assetName:
			target = &rel.Assets[i]
		case "SHA2-256SUMS":
			sums = &rel.Assets[i]
		}
	}
	if target == nil {
		return "", fmt.Errorf("Release %s 里没有 %s", rel.TagName, assetName)
	}
	want := strings.TrimSpace(strings.TrimPrefix(target.Digest, "sha256:"))
	if want == "" && sums != nil {
		body, err := fetchBytes(ctx, client, sums.URL, 2<<20)
		if err != nil {
			return "", fmt.Errorf("下载校验和失败: %w", err)
		}
		want = checksumFor(body, assetName)
	}
	if want == "" {
		return "", errors.New("Release 没有提供校验和，已拒绝自动安装")
	}

	debug("开始下载 %s（代理=%q HTTP_PROXY=%q HTTPS_PROXY=%q）", target.Name, proxy, os.Getenv("HTTP_PROXY"), os.Getenv("HTTPS_PROXY"))
	body, err := fetchBytesProgress(ctx, client, target.URL, 256<<20, progress)
	if err != nil {
		return "", fmt.Errorf("下载 yt-dlp 失败: %w；可在设置里填写代理，或手动下载到 %s", err, proc.ToolBinDir())
	}
	debug("下载完成 %d 字节", len(body))
	sum := sha256.Sum256(body)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
		return "", errors.New("yt-dlp 安装包校验失败")
	}
	dir := proc.ToolBinDir()
	debug("写入 %s", dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	final := filepath.Join(dir, localName)
	tmp, err := os.CreateTemp(dir, ".yt-dlp-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		return "", err
	}
	_ = os.Remove(final)
	if err := os.Rename(tmpName, final); err != nil {
		return "", err
	}
	return final, nil
}

func platformAsset() (asset string, local string) {
	switch runtime.GOOS {
	case "windows":
		return "yt-dlp.exe", "yt-dlp.exe"
	case "darwin":
		return "yt-dlp_macos", "yt-dlp"
	default:
		if runtime.GOARCH == "arm64" {
			return "yt-dlp_linux_aarch64", "yt-dlp"
		}
		return "yt-dlp_linux", "yt-dlp"
	}
}

func fetchRelease(ctx context.Context, client *http.Client, releaseURL string) (ghRelease, error) {
	body, err := fetchBytes(ctx, client, releaseURL, 4<<20)
	if err != nil {
		return ghRelease{}, err
	}
	var rel ghRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return ghRelease{}, fmt.Errorf("解析 Release 失败: %w", err)
	}
	if rel.TagName == "" || len(rel.Assets) == 0 {
		return ghRelease{}, errors.New("GitHub Release 里没有可用文件")
	}
	return rel, nil
}

// VersionAt runs `yt-dlp --version` directly. It is used as a fallback when the
// client library cannot create its temporary directory.
func VersionAt(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	proc.HideWindow(cmd)
	tmp := filepath.Join(proc.ToolBinDir(), "tmp")
	_ = os.MkdirAll(tmp, 0o700)
	env := make([]string, 0, len(os.Environ())+4)
	for _, item := range os.Environ() {
		upper := strings.ToUpper(item)
		if strings.HasPrefix(upper, "TMP=") || strings.HasPrefix(upper, "TEMP=") || strings.HasPrefix(upper, "TMPDIR=") {
			continue
		}
		env = append(env, item)
	}
	env = append(env,
		"TMP="+tmp,
		"TEMP="+tmp,
		"TMPDIR="+tmp,
		"PYTHONIOENCODING=utf-8",
	)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return "", errors.New("yt-dlp 没有返回版本号")
	}
	return v, nil
}

// LatestVersion returns the latest yt-dlp release tag (nightly by default).
func LatestVersion(ctx context.Context, proxy string) (string, error) {
	return LatestVersionChannel(ctx, proxy, "nightly")
}

// LatestVersionChannel returns the latest release tag for stable or nightly.
func LatestVersionChannel(ctx context.Context, proxy, channel string) (string, error) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	if channel == "" {
		channel = "nightly"
	}
	if channel != "stable" && channel != "nightly" {
		return "", fmt.Errorf("不支持的 yt-dlp 更新通道: %s", channel)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client, err := proxyClient(proxy)
	if err != nil {
		return "", err
	}
	releaseURL := releaseAPI
	if channel == "nightly" {
		releaseURL = nightlyReleaseAPI
	}
	rel, err := fetchRelease(ctx, client, releaseURL)
	if err != nil {
		return "", err
	}
	return rel.TagName, nil
}

func fetchBytesProgress(ctx context.Context, client *http.Client, rawURL string, limit int64, progress ProgressFunc) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Reelkeep/yt-dlp-installer")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var reader io.Reader = resp.Body
	if progress != nil {
		progress(0, resp.ContentLength, "yt-dlp")
		reader = &readProgress{reader: resp.Body, total: resp.ContentLength, progress: progress}
	}
	body, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("响应超过大小上限")
	}
	return body, nil
}

type readProgress struct {
	reader   io.Reader
	done     int64
	total    int64
	progress ProgressFunc
}

func (r *readProgress) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.done += int64(n)
		r.progress(r.done, r.total, "yt-dlp")
	}
	return n, err
}

func fetchBytes(ctx context.Context, client *http.Client, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Reelkeep/yt-dlp-installer")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("响应超过大小上限")
	}
	return body, nil
}

func checksumFor(sums []byte, name string) string {
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		file := strings.TrimPrefix(fields[len(fields)-1], "*")
		if file == name {
			h := strings.ToLower(fields[0])
			if len(h) == 64 {
				return h
			}
		}
	}
	return ""
}

func proxyClient(proxy string) (*http.Client, error) {
	// 显式代理时固定 HTTP/1.1；GitHub 的 release 资源在部分网络下
	// 走自定义 HTTP/2 transport 会卡在几 MB 处。
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     false,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       90 * time.Second,
	}
	if p := strings.TrimSpace(proxy); p != "" {
		u, err := url.Parse(p)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, errors.New("代理格式不对")
		}
		switch strings.ToLower(u.Scheme) {
		case "http", "https":
			tr.Proxy = http.ProxyURL(u)
		case "socks5", "socks5h":
			return nil, errors.New("自动安装暂不支持 socks5 代理，请手动下载 yt-dlp 并填写路径")
		default:
			return nil, errors.New("自动安装只支持 http/https 代理")
		}
	}
	return &http.Client{Transport: tr}, nil
}
