//go:build !windows

package proc

import (
	"os"
	"strings"
)

// SystemProxy 返回环境变量里的系统代理。
func SystemProxy() string { return systemProxy() }

func systemProxy() string {
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}
