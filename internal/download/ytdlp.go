package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	goytdlp "github.com/lrstanley/go-ytdlp"

	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

// runYtDlp 用 yt-dlp 下载需要合并音视频/字幕的站点，再移动进媒体目录。
//
// 参数、进度回调都走 go-ytdlp，避免再手写 --progress-template 和逐行解析。
func (m *Manager) runYtDlp(ctx context.Context, t *Task) error {
	settings := m.getSettings()
	bin := strings.TrimSpace(settings.YtDlp)
	if bin == "" {
		bin = ytdlp.Find("")
	}
	if bin == "" {
		return errors.New("yt-dlp 未安装：请先在设置里填写路径或自动下载")
	}
	page := strings.TrimSpace(t.M.URL)
	if _, err := ytdlp.ValidateURL(page); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(m.paths.DataDir, "ytdlp-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	cmd := goytdlp.New().
		SetExecutable(bin).
		Format("bv*+ba/b").
		MergeOutputFormat("mp4").
		NoPlaylist().
		IgnoreConfig().
		NoWarnings().
		Newline().
		SocketTimeout(20).
		Retries("3").
		Output(filepath.Join(tmp, "%(title).200B [%(id)s].%(ext)s"))
	if ff := proc.FindFFmpeg(settings.FFmpeg); ff != "" {
		cmd.FFmpegLocation(filepath.Dir(ff))
	}
	proxy := strings.TrimSpace(settings.Proxy)
	if proxy == "" {
		proxy = proc.SystemProxy()
	}
	if proxy != "" {
		cmd.Proxy(proxy)
	}
	// cookies.txt 由用户显式指定；Reelkeep 只把路径交给 yt-dlp，不读取内容。
	if ck := strings.TrimSpace(settings.YtDlpCookies); ck != "" {
		cmd.Cookies(ck)
	}
	if js := ytdlp.FindJSRuntime(settings.YtDlpJSRuntime); js != "" {
		cmd.JsRuntimes(js)
	}
	addHeaders := func(c *goytdlp.Command) {
		for k, v := range parseHeaders(t.M.Headers) {
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			if k == "" || strings.ContainsAny(k+v, "\r\n") {
				continue
			}
			// 凭据不放进 argv（进程列表可见）；登录内容统一走 cookies.txt。
			switch strings.ToLower(k) {
			case "cookie", "authorization", "proxy-authorization":
				continue
			}
			c.AddHeaders(k + ": " + v)
		}
	}
	addHeaders(cmd)
	// 不在命令行里塞 Cookie（进程列表可见）。登录内容统一走设置里的
	// cookies.txt，由 yt-dlp 自己读取。
	cmd.ProgressFunc(500*time.Millisecond, func(u goytdlp.ProgressUpdate) {
		m.applyYtDlpProgress(t, int64(u.DownloadedBytes), int64(u.TotalBytes))
	})
	cmd.SetEnvVar("TMP", tmp).
		SetEnvVar("TEMP", tmp).
		SetEnvVar("TMPDIR", tmp).
		SetEnvVar("PYTHONIOENCODING", "utf-8")

	res, err := cmd.Run(ctx, page)
	if err != nil {
		if _, ok := goytdlp.IsParsingError(err); ok {
			// 旧版 yt-dlp 不认识新参数：去掉 JS runtime、进度模板等，只保留最小参数集。
			cmd = goytdlp.New().
				SetExecutable(bin).
				Format("bv*+ba/b").
				MergeOutputFormat("mp4").
				NoPlaylist().
				IgnoreConfig().
				NoWarnings().
				Output(filepath.Join(tmp, "%(title).200B [%(id)s].%(ext)s"))
			if ff := proc.FindFFmpeg(settings.FFmpeg); ff != "" {
				cmd.FFmpegLocation(filepath.Dir(ff))
			}
			if proxy != "" {
				cmd.Proxy(proxy)
			}
			if ck := strings.TrimSpace(settings.YtDlpCookies); ck != "" {
				cmd.Cookies(ck)
			}
			addHeaders(cmd)
			cmd.SetEnvVar("TMP", tmp).
				SetEnvVar("TEMP", tmp).
				SetEnvVar("TMPDIR", tmp).
				SetEnvVar("PYTHONIOENCODING", "utf-8")
			res, err = cmd.Run(ctx, page)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		msg := ""
		if res != nil {
			msg = strings.TrimSpace(res.Stderr)
		}
		if msg == "" {
			msg = err.Error()
		}
		if hint := ytdlp.Explain(msg); hint != msg {
			return fmt.Errorf("yt-dlp 下载失败: %s（原始提示：%s）", hint, tailText(msg, 800))
		}
		return fmt.Errorf("yt-dlp 下载失败: %s", tailText(msg, 1200))
	}
	src, err := largestMedia(tmp)
	if err != nil {
		return err
	}
	if st, err := os.Stat(src); err == nil {
		m.mu.Lock()
		t.M.Bytes = st.Size()
		t.M.Total = st.Size()
		m.mu.Unlock()
	}
	final, _ := m.pathsFor(t)
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return err
	}
	_ = os.Remove(final)
	if strings.EqualFold(filepath.Ext(src), ".mp4") {
		if err := os.Rename(src, final); err != nil {
			return err
		}
		m.setFinalTaskSize(t, final)
		return nil
	}
	// 非 mp4 容器尝试无损转封装，失败时给出明确错误，避免写入坏文件。
	ff := proc.FindFFmpeg(settings.FFmpeg)
	if ff == "" {
		return fmt.Errorf("下载完成但文件是 %s，需要 ffmpeg 转封装为 mp4", filepath.Ext(src))
	}
	part := final + ".part"
	_ = os.Remove(part)
	ffCmd := exec.CommandContext(ctx, ff, "-y", "-i", src, "-c", "copy", "-movflags", "+faststart", "-f", "mp4", part)
	proc.HideWindow(ffCmd)
	var ffErr bytes.Buffer
	ffCmd.Stderr = &ffErr
	if err := ffCmd.Run(); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("ffmpeg 转封装失败: %s", tailText(strings.TrimSpace(ffErr.String()), 800))
	}
	if err := os.Rename(part, final); err != nil {
		_ = os.Remove(part)
		return err
	}
	m.setFinalTaskSize(t, final)
	return nil
}

func (m *Manager) setFinalTaskSize(t *Task, path string) {
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	m.mu.Lock()
	t.M.Bytes = st.Size()
	t.M.Total = st.Size()
	m.mu.Unlock()
}

// applyYtDlpProgress 把 go-ytdlp 的进度回调写进任务。
// 分离音视频会分两次下载，字节数会回退；这里只取最大值，避免进度条倒退。
func (m *Manager) applyYtDlpProgress(t *Task, downloaded, total int64) {
	if downloaded <= 0 && total <= 0 {
		return
	}
	now := time.Now()
	m.mu.Lock()
	if downloaded > t.M.Bytes {
		t.M.Bytes = downloaded
	}
	if total > t.M.Total {
		t.M.Total = total
	}
	if downloaded > 0 {
		if t.lastAt.IsZero() || downloaded < t.lastBytes {
			t.lastAt, t.lastBytes = now, downloaded
		} else if dt := now.Sub(t.lastAt).Seconds(); dt >= 0.3 {
			t.speed = int64(float64(downloaded-t.lastBytes) / dt)
			t.lastAt, t.lastBytes = now, downloaded
		}
	}
	m.mu.Unlock()
}

func largestMedia(dir string) (string, error) {
	var best string
	var bestSize int64
	bestVideo := false
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".part", ".ytdl", ".json", ".jpg", ".jpeg", ".png", ".webp", ".vtt", ".srt", ".ass", ".description":
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		video := ext == ".mp4" || ext == ".mkv" || ext == ".webm" || ext == ".mov" || ext == ".flv" || ext == ".ts"
		if video && !bestVideo {
			best, bestSize, bestVideo = path, info.Size(), true
			return nil
		}
		if video == bestVideo && info.Size() > bestSize {
			best, bestSize = path, info.Size()
		}
		return nil
	})
	if best == "" {
		return "", errors.New("yt-dlp 没有产出媒体文件")
	}
	return best, nil
}

func tailText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "…" + string(r[len(r)-n:])
}
