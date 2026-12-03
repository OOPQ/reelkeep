//go:build windows

package netproxy

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func systemSettings() (httpRaw, httpsRaw string, exceptions []string, ok bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return "", "", nil, false
	}
	defer k.Close()
	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil {
		return "", "", nil, false
	}
	override, _, _ := k.GetStringValue("ProxyOverride")
	exceptions = splitList(override)
	exceptions = append(exceptions, splitList(os.Getenv("NO_PROXY"))...)
	exceptions = append(exceptions, splitList(os.Getenv("no_proxy"))...)
	if enabled == 0 {
		// 没有 WinINET 代理时仍允许环境变量代理；PAC 按直连处理（和 Captae 一致）。
		if pac, _, _ := k.GetStringValue("AutoConfigURL"); strings.TrimSpace(pac) != "" {
			return "", "", exceptions, true
		}
		return "", "", exceptions, false
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil {
		return "", "", exceptions, true
	}
	httpRaw, httpsRaw = parseWindowsServer(server)
	if httpRaw == "" && httpsRaw == "" {
		// 有些工具只写 AutoConfigURL（PAC）；Reelkeep 不执行 PAC，按直连处理，
		// 和 Captae 的行为一致。没有 PAC 时再退回环境变量。
		if pac, _, _ := k.GetStringValue("AutoConfigURL"); strings.TrimSpace(pac) != "" {
			return "", "", exceptions, true
		}
		return "", "", exceptions, false
	}
	return httpRaw, httpsRaw, exceptions, true
}
