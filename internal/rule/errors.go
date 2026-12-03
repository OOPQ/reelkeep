package rule

import (
	"errors"
	"strings"
)

// ErrNoDirectMedia 表示解析出的候选地址都不是音视频，不能进入原生下载。
var ErrNoDirectMedia = errors.New("没有解析到可用的音视频直链")

// CodeFor 把源错误映射成稳定错误码，前端不依赖中文文案。
func CodeFor(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, ErrChallenge):
		return "source_challenge"
	case errors.Is(err, ErrNoDirectMedia):
		return "source_no_media"
	case errors.Is(err, ErrNetwork):
		return "source_network"
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "需要登录"), strings.Contains(lower, "login required"),
		strings.Contains(lower, "cookie"), strings.Contains(lower, "sign in"):
		return "source_auth_required"
	case strings.HasPrefix(msg, "HTTP 403"), strings.HasPrefix(msg, "HTTP 429"),
		strings.HasPrefix(msg, "HTTP 503"), strings.Contains(lower, "风控"),
		strings.Contains(lower, "http error 403"), strings.Contains(lower, "http error 429"):
		return "source_blocked"
	}
	return "source_failed"
}
