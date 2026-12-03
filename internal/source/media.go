package source

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// MediaProbe 是对候选下载地址的轻量探测结果。
// 只取 Range: bytes=0-0 的响应头和图前 512 字节，不下载正片。
type MediaProbe struct {
	URL         string
	ContentType string
	Media       bool
	Mode        string
}

// ProbeMedia 探测一个候选地址是否真的返回音视频。
// 调用方负责设置超时、代理和 Cookie；这里只做一次 HTTP 请求。
func ProbeMedia(ctx context.Context, client *http.Client, rawURL string, headers map[string]string) (MediaProbe, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return MediaProbe{URL: rawURL}, fmt.Errorf("候选不是 http(s) 地址: %q", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return MediaProbe{URL: rawURL}, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req)
	if err != nil {
		return MediaProbe{URL: rawURL}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		return MediaProbe{URL: rawURL, ContentType: resp.Header.Get("Content-Type")}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	head, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	finalURL := u.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return MediaProbe{
		URL:         finalURL,
		ContentType: resp.Header.Get("Content-Type"),
		Media:       !LooksNonMedia(resp.Header.Get("Content-Type"), head),
		Mode:        mediaModeFor(finalURL),
	}, nil
}

// LooksNonMedia 判断响应是否明确是网页、图片或结构化文本，而不是音视频。
// text/plain 不拦：m3u8 清单经常使用它。
func LooksNonMedia(contentType string, head []byte) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "font/") {
		return true
	}
	switch {
	case strings.HasPrefix(ct, "text/html"), strings.HasPrefix(ct, "application/xhtml"),
		strings.HasPrefix(ct, "application/json"), strings.HasPrefix(ct, "application/xml"),
		strings.HasPrefix(ct, "text/xml"), strings.Contains(ct, "javascript"),
		strings.Contains(ct, "text/css"):
		return true
	}
	head = bytes.TrimSpace(head)
	if len(head) >= 2 && head[0] == 0xff && head[1] == 0xd8 {
		return true
	}
	if len(head) >= 4 && string(head[:4]) == "\x89PNG" {
		return true
	}
	if len(head) >= 3 && string(head[:3]) == "GIF" {
		return true
	}
	lower := strings.ToLower(string(head))
	if strings.HasPrefix(lower, "<!doctype") || strings.HasPrefix(lower, "<html") || strings.HasPrefix(lower, "<?xml") {
		return true
	}
	return false
}

func mediaModeFor(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ModeHTTP
	}
	p := strings.ToLower(u.Path)
	if strings.HasSuffix(p, ".m3u8") || strings.HasSuffix(p, ".mpd") {
		return ModeHLS
	}
	return ModeHTTP
}
