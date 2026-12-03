// Package netproxy 解析“设置里的代理 / 系统代理”，供抓取、封面、下载共用。
package netproxy

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Mode 是代理模式：跟随系统 / 不用代理 / 手动。
type Mode string

const (
	ModeSystem Mode = "system"
	ModeNone   Mode = "none"
	ModeManual Mode = "manual"
)

// Config 是用户保存的代理设置。Manual 只在 ModeManual 时生效。
type Config struct {
	Mode   string
	Manual string
}

// NewConfig 统一代理模式；空值和未知值按跟随系统处理，兼容旧配置。
func NewConfig(mode, manual string) Config {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "none":
		return Config{Mode: string(ModeNone)}
	case "manual":
		return Config{Mode: string(ModeManual), Manual: strings.TrimSpace(manual)}
	case "system":
		return Config{Mode: string(ModeSystem)}
	default:
		return Config{Mode: string(ModeSystem)}
	}
}

// Effective 是解析后的代理：HTTP/HTTPS 分开，NoProxy 是系统绕过列表。
type Effective struct {
	Mode    string
	HTTP    *url.URL
	HTTPS   *url.URL
	NoProxy []string
}

// Effective 解析当前配置。系统代理每 30 秒重建一次，所以调用方应在每次请求/命令前取。
func (c Config) Effective() Effective {
	if strings.EqualFold(c.Mode, string(ModeNone)) {
		return Effective{Mode: string(ModeNone)}
	}
	if strings.EqualFold(c.Mode, string(ModeManual)) {
		raw := normalize(c.Manual)
		if raw == "" {
			return Effective{Mode: string(ModeManual)}
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return Effective{Mode: string(ModeManual)}
		}
		return Effective{Mode: string(ModeManual), HTTP: u, HTTPS: u}
	}
	return systemEffective()
}

func (e Effective) Active() bool { return e.HTTP != nil || e.HTTPS != nil }

// URLString 返回可供旧接口使用的代理地址：优先 HTTPS，其次 HTTP。
func (e Effective) URLString() string {
	if e.HTTPS != nil {
		return e.HTTPS.String()
	}
	if e.HTTP != nil {
		return e.HTTP.String()
	}
	return ""
}

// ProxyFor 为单个 HTTP 请求选代理；本机和系统绕过列表永远直连。
func (e Effective) ProxyFor(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	if e.bypasses(req.URL.Hostname()) {
		return nil, nil
	}
	if strings.EqualFold(req.URL.Scheme, "https") && e.HTTPS != nil {
		return e.HTTPS, nil
	}
	if e.HTTP != nil {
		return e.HTTP, nil
	}
	return e.HTTPS, nil
}

// YtdlpArgs 返回 yt-dlp 的代理参数。跟随系统时不传 --proxy，改由 HTTP(S)_PROXY 环境变量生效，
// 这样 no_proxy / Windows ProxyOverride 仍然有效；不用代理时明确传空串，覆盖继承的环境变量。
func (e Effective) YtdlpArgs() []string {
	switch strings.ToLower(e.Mode) {
	case string(ModeNone):
		return []string{"--proxy", ""}
	case string(ModeManual):
		if u := e.HTTPS; u != nil {
			return []string{"--proxy", u.String()}
		}
		if u := e.HTTP; u != nil {
			return []string{"--proxy", u.String()}
		}
	}
	return nil
}

// Env 返回要注入子进程的代理环境变量。不用代理时显式清空，避免继承 shell / 系统里的代理。
func (e Effective) Env() map[string]string {
	out := map[string]string{}
	switch strings.ToLower(e.Mode) {
	case string(ModeNone):
		out["http_proxy"] = ""
		out["HTTP_PROXY"] = ""
		out["https_proxy"] = ""
		out["HTTPS_PROXY"] = ""
		out["all_proxy"] = ""
		out["ALL_PROXY"] = ""
		out["no_proxy"] = ""
		out["NO_PROXY"] = ""
		return out
	case string(ModeManual):
		if e.HTTPS != nil {
			out["https_proxy"] = e.HTTPS.String()
			out["HTTPS_PROXY"] = e.HTTPS.String()
		}
		if e.HTTP != nil {
			out["http_proxy"] = e.HTTP.String()
			out["HTTP_PROXY"] = e.HTTP.String()
		}
	default:
		if e.HTTPS != nil {
			out["https_proxy"] = e.HTTPS.String()
			out["HTTPS_PROXY"] = e.HTTPS.String()
		}
		if e.HTTP != nil {
			out["http_proxy"] = e.HTTP.String()
			out["HTTP_PROXY"] = e.HTTP.String()
		}
		if len(e.NoProxy) > 0 {
			list := strings.Join(e.envNoProxy(), ",")
			out["no_proxy"] = list
			out["NO_PROXY"] = list
		}
	}
	return out
}

// envNoProxy 把 Windows ProxyOverride 的写法整理成 Python/yt-dlp 能识别的 NO_PROXY：
// "*zhihu.com" → "zhihu.com"；去掉 "<local>"，并补上本机地址。
func (e Effective) envNoProxy() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(e.NoProxy)+3)
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	for _, raw := range e.NoProxy {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if p == "*" {
			return []string{"*"}
		}
		if p == "<local>" {
			continue
		}
		p = strings.TrimPrefix(p, "*")
		if p == "" {
			continue
		}
		add(p)
	}
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		add(host)
	}
	return out
}

func (e Effective) bypasses(host string) bool {
	if IsLoopback(host) {
		return true
	}
	for _, pattern := range e.NoProxy {
		if matchNoProxy(pattern, host) {
			return true
		}
	}
	return false
}

func matchNoProxy(pattern, host string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	h := strings.ToLower(strings.TrimSpace(host))
	if p == "" || h == "" {
		return false
	}
	if p == "*" {
		return true
	}
	if p == "<local>" {
		return !strings.Contains(h, ".")
	}
	if strings.HasPrefix(p, "*.") {
		return strings.HasSuffix(h, p[1:])
	}
	p = strings.TrimPrefix(p, "*")
	p = strings.TrimPrefix(p, ".")
	if strings.Contains(p, "*") {
		prefix, suffix, _ := strings.Cut(p, "*")
		return strings.HasPrefix(h, prefix) && strings.HasSuffix(h, suffix)
	}
	if strings.HasPrefix(p, ".") {
		return strings.HasSuffix(h, p) || h == strings.TrimPrefix(p, ".")
	}
	return h == p || strings.HasSuffix(h, "."+p)
}

// systemEffective 读取系统代理；读不到时再退回环境变量。
func systemEffective() Effective {
	httpRaw, httpsRaw, exceptions, ok := systemSettings()
	if !ok {
		return effectiveFromEnv()
	}
	return Effective{
		Mode:    string(ModeSystem),
		HTTP:    parseURL(httpRaw),
		HTTPS:   parseURL(httpsRaw),
		NoProxy: normalizeExceptions(exceptions),
	}
}

func effectiveFromEnv() Effective {
	get := func(keys ...string) string {
		for _, key := range keys {
			if v := strings.TrimSpace(os.Getenv(key)); v != "" {
				return normalize(v)
			}
		}
		return ""
	}
	httpRaw := get("HTTP_PROXY", "http_proxy")
	httpsRaw := get("HTTPS_PROXY", "https_proxy")
	if httpRaw == "" && httpsRaw == "" {
		// all_proxy：socks 转 socks5，其它同时用于 http/https。
		if all := get("ALL_PROXY", "all_proxy"); all != "" {
			if strings.HasPrefix(strings.ToLower(all), "socks") {
				all = "socks5://" + strings.TrimPrefix(strings.TrimPrefix(all, "socks5://"), "socks://")
			}
			httpRaw, httpsRaw = all, all
		}
	}
	if httpRaw == "" && httpsRaw == "" {
		return Effective{Mode: string(ModeSystem)}
	}
	exceptions := append(splitList(os.Getenv("NO_PROXY")), splitList(os.Getenv("no_proxy"))...)
	return Effective{
		Mode:    string(ModeSystem),
		HTTP:    parseURL(httpRaw),
		HTTPS:   parseURL(httpsRaw),
		NoProxy: normalizeExceptions(exceptions),
	}
}

func parseURL(raw string) *url.URL {
	raw = normalize(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	return u
}

func normalizeExceptions(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			item = strings.TrimSpace(item)
			if item == "" || seen[item] {
				continue
			}
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

func splitList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' })
	return parts
}

// URL 返回生效的代理地址：显式设置 > 环境变量 > 系统代理（Windows 注册表）。
// 旧调用方仍可用；新代码优先使用 Config.Effective()。
func URL(explicit string) string {
	if s := normalize(strings.TrimSpace(explicit)); s != "" {
		return s
	}
	eff := systemEffective()
	if eff.HTTPS != nil {
		return eff.HTTPS.String()
	}
	if eff.HTTP != nil {
		return eff.HTTP.String()
	}
	return ""
}

// ProxyURL 把生效代理转成 url.URL；没有代理时返回 nil。
func ProxyURL(explicit string) (*url.URL, error) {
	raw := URL(explicit)
	if raw == "" {
		return nil, nil
	}
	return url.Parse(raw)
}

// RequestProxy 和 ProxyURL 相同，但本机/回环地址永远直连（避免本地测试、媒体服务被代理）。
func RequestProxy(explicit string, req *http.Request) (*url.URL, error) {
	if req != nil && req.URL != nil && IsLoopback(req.URL.Hostname()) {
		return nil, nil
	}
	return ProxyURL(explicit)
}

// IsLoopback 判断主机名是不是 localhost / 回环 IP。
func IsLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// IsProxyAddr 判断拨号目标是不是本机/系统代理，避免 SSRF 防护误拦代理。
func IsProxyAddr(addr string, pu *url.URL) bool {
	if pu == nil || pu.Host == "" {
		return false
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ph, pp := pu.Hostname(), pu.Port()
	if pp == "" {
		if strings.EqualFold(pu.Scheme, "https") {
			pp = "443"
		} else {
			pp = "80"
		}
	}
	return strings.EqualFold(host, ph) && port == pp
}

func normalize(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "=") {
		raw = pickServer(raw)
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	return raw
}

// pickServer 处理 Windows 的 "http=host:port;https=host:port" 形式。
func pickServer(raw string) string {
	m := map[string]string{}
	for _, part := range strings.Split(raw, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			m[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	for _, k := range []string{"https", "http", "socks", "socks5"} {
		if v := m[k]; v != "" {
			if k == "socks" || k == "socks5" {
				return "socks5://" + strings.TrimPrefix(strings.TrimPrefix(v, "socks5://"), "socks://")
			}
			return v
		}
	}
	return ""
}

// parseWindowsServer 从 ProxyServer 里分别取 HTTP / HTTPS；没有分协议时两者相同。
func parseWindowsServer(raw string) (httpRaw, httpsRaw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if !strings.Contains(raw, "=") {
		raw = normalize(raw)
		return raw, raw
	}
	httpRaw, httpsRaw = "", ""
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = normalize(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		switch key {
		case "http":
			httpRaw = value
		case "https":
			httpsRaw = value
		case "socks", "socks5":
			socksHost := strings.TrimPrefix(strings.TrimPrefix(value, "socks5://"), "socks://")
			socksHost = strings.TrimPrefix(socksHost, "http://")
			socks := "socks5://" + socksHost
			if httpRaw == "" {
				httpRaw = socks
			}
			if httpsRaw == "" {
				httpsRaw = socks
			}
		}
	}
	return httpRaw, httpsRaw
}
