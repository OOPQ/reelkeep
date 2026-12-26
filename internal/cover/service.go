package cover

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/jsonx"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/store"
)

// Deps 是封面服务依赖的外部能力；Store 为 nil 时只提供无状态能力（路径、抽帧、图片下载）。
type Deps struct {
	CoversDir      string
	ThumbsDir      string
	DataDir        string
	Store          *store.Store
	Rows           func() []model.Row
	LookupToken    func(token string) (model.Row, bool)
	LookupUID      func(uid string) (model.Row, bool)
	UIDForToken    func(token string) string
	FFmpeg         func() string
	Proxy          func() netproxy.Config
	OnCoverChanged func()
	OnBump         func(rowsChanged bool)
}

// Service 负责封面路径、下载/抽帧、持久化任务队列、封面状态投影与 cover-map。
type Service struct {
	d Deps

	wake   chan struct{}
	cancel context.CancelFunc

	mu    sync.Mutex
	hosts map[string]*circuit

	imgMu      sync.RWMutex
	imageFetch func(rawURL string) ([]byte, error)
}

func NewService(d Deps) *Service {
	return &Service{d: d, wake: make(chan struct{}, 1)}
}

// SetImageFetch 注入自定义图片下载（测试用）；nil 恢复内置下载。
func (s *Service) SetImageFetch(fn func(rawURL string) ([]byte, error)) {
	s.imgMu.Lock()
	s.imageFetch = fn
	s.imgMu.Unlock()
}

func (s *Service) imageFetchFn() func(string) ([]byte, error) {
	s.imgMu.RLock()
	defer s.imgMu.RUnlock()
	return s.imageFetch
}

func (s *Service) coverChanged() {
	if s.d.OnCoverChanged != nil {
		s.d.OnCoverChanged()
	}
}

func (s *Service) bump(rowsChanged bool) {
	if s.d.OnBump != nil {
		s.d.OnBump(rowsChanged)
	}
}

func (s *Service) ffmpegPath() string {
	if s.d.FFmpeg == nil {
		return ""
	}
	return s.d.FFmpeg()
}

func (s *Service) proxyConfig() netproxy.Config {
	if s.d.Proxy == nil {
		return netproxy.Config{}
	}
	return s.d.Proxy()
}

// CoverUID 返回条目的稳定封面 UID；没有 UID 时按来源/ID/token 推导。
func CoverUID(row model.Row) string {
	uid := strings.TrimSpace(row.UID)
	if uid == "" {
		uid = model.MediaUID(row.Source, row.SourceID, row.Token)
	}
	return uid
}

// FileVersion 用文件内容哈希做缓存版本号。
func FileVersion(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) uidForToken(token string) string {
	if s.d.UIDForToken == nil {
		return ""
	}
	return s.d.UIDForToken(token)
}

func (s *Service) CoverPath(token string) string {
	if uid := s.uidForToken(token); uid != "" {
		return filepath.Join(s.d.CoversDir, uid+".jpg")
	}
	return s.LegacyCoverPath(token)
}

func (s *Service) ThumbPath(token string) string {
	if uid := s.uidForToken(token); uid != "" {
		return filepath.Join(s.d.ThumbsDir, uid+".jpg")
	}
	return s.LegacyThumbPath(token)
}

func (s *Service) LegacyCoverPath(token string) string {
	return filepath.Join(s.d.CoversDir, token+".jpg")
}

func (s *Service) LegacyThumbPath(token string) string {
	return filepath.Join(s.d.ThumbsDir, token+".jpg")
}

func (s *Service) HasCover(token string) bool {
	for _, p := range []string{s.CoverPath(token), s.LegacyCoverPath(token)} {
		if st, err := os.Stat(p); err == nil && st.Size() > 1024 {
			return true
		}
	}
	return false
}

func (s *Service) MakeThumb(token, coverPath string) {
	_ = MakeThumb(coverPath, s.ThumbPath(token), 120)
}

func (s *Service) SaveCover(token string, b []byte) error {
	if err := os.MkdirAll(s.d.CoversDir, 0o755); err != nil {
		return err
	}
	normalized, err := Normalize(b)
	if err != nil {
		return fmt.Errorf("封面格式不支持: %w", err)
	}
	b = normalized
	tmp, err := os.CreateTemp(s.d.CoversDir, "cover-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	path := s.CoverPath(token)
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	_ = os.Remove(path + ".missing")
	s.MakeThumb(token, path)
	if s.d.Store != nil && s.d.LookupToken != nil {
		if row, ok := s.d.LookupToken(token); ok {
			if uid := CoverUID(row); uid != "" {
				if st, err := os.Stat(path); err == nil {
					_ = s.d.Store.SetCoverAssetReady(uid, FileVersion(path), path, "image/jpeg", st.Size())
				}
			}
		}
	}
	s.coverChanged()
	return nil
}

// GenerateFrameCover 用 FFmpeg 抽视频第一帧作为封面。
func (s *Service) GenerateFrameCover(ctx context.Context, row model.Row) error {
	if row.FilePath == "" {
		return fmt.Errorf("没有本地文件")
	}
	ffmpeg := s.ffmpegPath()
	if ffmpeg == "" {
		return fmt.Errorf("未配置 ffmpeg")
	}
	path := s.CoverPath(row.Token)
	tmp := filepath.Join(s.d.CoversDir, row.Token+".frame.tmp.jpg")
	_ = os.MkdirAll(s.d.CoversDir, 0o755)
	_ = os.Remove(tmp)
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", "0", "-i", row.FilePath,
		"-frames:v", "1", "-vf", "scale=720:-2", "-q:v", "3", tmp)
	proc.HideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(tmp)
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return fmt.Errorf("%s", msg)
	}
	st, err := os.Stat(tmp)
	if err != nil || st.Size() <= 1024 {
		_ = os.Remove(tmp)
		return fmt.Errorf("第一帧输出为空")
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(path + ".missing")
	s.MakeThumb(row.Token, path)
	if s.d.Store != nil {
		if uid := CoverUID(row); uid != "" {
			if st, err := os.Stat(path); err == nil {
				_ = s.d.Store.SetCoverAssetReady(uid, FileVersion(path), path, "image/jpeg", st.Size())
			}
		}
	}
	s.coverChanged()
	return nil
}

// MakeLocalCover 从本地视频抽一帧写到 dest（封面修复用）。
func (s *Service) MakeLocalCover(video, dest string) bool {
	ff := s.ffmpegPath()
	if ff == "" {
		return false
	}
	if st, err := os.Stat(video); err != nil || st.Size() == 0 {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	args := []string{"-y", "-nostdin", "-loglevel", "error", "-ss", "1", "-i", video,
		"-frames:v", "1", "-q:v", "3", dest}
	cmd := exec.CommandContext(ctx, ff, args...)
	proc.HideWindow(cmd)
	if err := cmd.Run(); err != nil {
		return false
	}
	st, err := os.Stat(dest)
	return err == nil && st.Size() > 1024
}

func (s *Service) FetchImage(ctx context.Context, rawURL string) ([]byte, error) {
	return s.FetchImageWithReferer(ctx, rawURL, "")
}

// FetchImageWithReferer 用于 CDN 校验 Referer 的封面：页面预览能直连，服务端缓存需要带 Referer。
func (s *Service) FetchImageWithReferer(ctx context.Context, rawURL, referer string) ([]byte, error) {
	if fn := s.imageFetchFn(); fn != nil {
		return fn(rawURL)
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("封面地址不合法")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36")
	if ref := strings.TrimSpace(referer); ref != "" {
		if ru, err := url.Parse(ref); err == nil && (ru.Scheme == "http" || ru.Scheme == "https") {
			req.Header.Set("Referer", ref)
		}
	}
	eff := s.proxyConfig().Effective()
	tr := &http.Transport{
		DialContext:           imageDial,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConnsPerHost:   4,
		Proxy:                 eff.ProxyFor,
	}
	for _, pu := range []*url.URL{eff.HTTP, eff.HTTPS} {
		if pu == nil {
			continue
		}
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			if netproxy.IsProxyAddr(addr, pu) {
				return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
			}
			return imageDial(ctx, network, addr)
		}
		break
	}
	client := &http.Client{Timeout: 25 * time.Second, Transport: tr}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// imageDial 拒绝内网地址，并优先 IPv4（封面 CDN 常见 IPv6 不通）。
func imageDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("解析失败: %s", host)
	}
	d := &net.Dialer{Timeout: 8 * time.Second}
	var lastErr error
	for pass := 0; pass < 2; pass++ {
		for _, ip := range ips {
			if isPrivate(ip.IP) {
				continue
			}
			if pass == 0 && ip.IP.To4() == nil {
				continue
			}
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("拒绝访问内网地址: %s", host)
	}
	return nil, lastErr
}

func isPrivate(ip net.IP) bool {
	return ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// CoverMapPath 是「时间轴快照当封面」的映射文件路径。
func (s *Service) CoverMapPath() string { return filepath.Join(s.d.DataDir, "cover-map.json") }

func (s *Service) ReadCoverMap() map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(s.CoverMapPath())
	if err != nil {
		return out
	}
	var m map[string]string
	if jsonx.Unmarshal(b, &m) == nil {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func (s *Service) WriteCoverMap(m map[string]string) error {
	b, _ := json.MarshalIndent(m, "", "  ")
	tmp := s.CoverMapPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.CoverMapPath())
}
