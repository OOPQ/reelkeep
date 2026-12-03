//go:build !windows

package netproxy

import "os"

func systemSettings() (httpRaw, httpsRaw string, exceptions []string, ok bool) {
	get := func(keys ...string) string {
		for _, key := range keys {
			if v := os.Getenv(key); v != "" {
				return v
			}
		}
		return ""
	}
	httpRaw = get("HTTP_PROXY", "http_proxy")
	httpsRaw = get("HTTPS_PROXY", "https_proxy")
	all := get("ALL_PROXY", "all_proxy")
	if all != "" {
		if httpRaw == "" {
			httpRaw = all
		}
		if httpsRaw == "" {
			httpsRaw = all
		}
	}
	exceptions = append(exceptions, splitList(os.Getenv("NO_PROXY"))...)
	exceptions = append(exceptions, splitList(os.Getenv("no_proxy"))...)
	return httpRaw, httpsRaw, exceptions, true
}
