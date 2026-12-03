package rule

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/netproxy"
)

const defaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"

// ErrChallenge 表示被反爬挑战页拦截（需要浏览器/登录）。
var ErrChallenge = errors.New("被反爬挑战页拦截")

// ErrNetwork 表示网络层失败（连不上、超时、TLS 握手失败等），调用方应中断整轮抓取。
var ErrNetwork = errors.New("网络异常")

var challengeMarkers = []string{
	"just a moment", "cf-challenge", "cf_chl_", "checking your browser",
	"verify you are human", "attention required", "ddos protection",
	"人机验证", "安全验证", "请完成验证", "正在验证您",
}

// looksLikeChallenge 判断响应是不是挑战/拦截页。
func looksLikeChallenge(status int, body []byte) bool {
	lb := strings.ToLower(string(body))
	for _, m := range challengeMarkers {
		if strings.Contains(lb, m) {
			return true
		}
	}
	// 403/429/503 且响应很短：基本是拦截页，而不是正常内容
	if status == 403 || status == 429 || status == 503 || status == 302 {
		if len(bytes.TrimSpace(body)) < 512 {
			return true
		}
	}
	return false
}

// Fetcher 是解析器唯一允许的网络入口。
type Fetcher interface {
	Get(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error)
}

// HTTPFetcher 只允许访问 baseUrl 与 hosts 里声明的域名，并拦截内网地址。
type HTTPFetcher struct {
	client   *http.Client
	allowed  map[string]bool
	ua       string
	maxBytes int64
	timeout  time.Duration
	limiter  *hostLimiter

	auth     *Auth
	baseHost string
	cookieFn func() string

	render     string
	tlsProfile string
	proxyFn    func() netproxy.Config
	allowProxy bool

	tlsMu     sync.Mutex
	tlsClient any // *tlsclient client，按 profile+代理 缓存
	tlsKey    string

	sourceID string
	bs       *browserState

	cookieSink func(string) // 浏览器拿到的 Cookie 回灌（由 Manager 注入）
}

// SetCookieSink 注入「浏览器 Cookie 写回凭据」的回调。
func (f *HTTPFetcher) SetCookieSink(fn func(string)) { f.cookieSink = fn }

// pkgID 返回源 id（浏览器 profile 目录用）。
func (f *HTTPFetcher) pkgID() string {
	if f.sourceID != "" {
		return f.sourceID
	}
	return "default"
}

// SetCookieProvider 注入登录 Cookie 提供者（来自加密凭据存储）。
func (f *HTTPFetcher) SetCookieProvider(fn func() string) { f.cookieFn = fn }

// NewHTTPFetcher 按解析器定义构建抓取器。proxyFn 返回当前代理设置。
func NewHTTPFetcher(p *Package, proxyFn func() netproxy.Config) (*HTTPFetcher, error) {
	u, err := url.Parse(p.BaseURL)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("baseUrl 不合法: %q", p.BaseURL)
	}
	allowed := map[string]bool{strings.ToLower(u.Hostname()): true}
	for _, h := range p.Hosts {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			allowed[h] = true
		}
	}
	f := &HTTPFetcher{
		allowed: allowed, ua: p.Defaults.UserAgent, maxBytes: p.Defaults.MaxBytes,
		auth: p.Auth, baseHost: strings.ToLower(u.Hostname()),
		limiter:    newHostLimiter(rateLimit(p)),
		render:     strings.ToLower(strings.TrimSpace(p.Defaults.Render)),
		tlsProfile: strings.ToLower(strings.TrimSpace(p.Defaults.TLSProfile)),
		proxyFn:    proxyFn,
		allowProxy: !strings.EqualFold(p.Defaults.Proxy, "none"),
		sourceID:   p.ID,
		bs:         &browserState{},
	}
	if f.ua == "" {
		f.ua = defaultUA
	}
	if f.maxBytes <= 0 {
		f.maxBytes = 8 << 20
	}
	timeout := time.Duration(p.Defaults.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	f.timeout = timeout
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// 本地代理（如 127.0.0.1:7890）本身是内网地址，必须放行；
			// 目标站点的直连仍然走 safeDial 的 SSRF 检查。
			if isProxyAddr(addr, effectiveProxy(p, proxyFn)) {
				return dialer.DialContext(ctx, network, addr)
			}
			return safeDial(ctx, dialer, network, addr)
		},
		TLSHandshakeTimeout:   10 * time.Second,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	// 代理每个请求动态决定：UI 里改设置后不需要重建所有源。
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		if strings.EqualFold(p.Defaults.Proxy, "none") {
			return nil, nil
		}
		cfg := netproxy.Config{}
		if proxyFn != nil {
			cfg = proxyFn()
		}
		return cfg.Effective().ProxyFor(req)
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Timeout:   timeout,
		Transport: tr,
		Jar:       jar, // 保留 JSESSIONID 之类的会话 Cookie
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("重定向次数过多")
			}
			return f.checkURL(req.URL)
		},
	}
	f.client = client
	return f, nil
}

// Allowed 校验一个地址能否访问（下载器解析地址时也用它）。
func (f *HTTPFetcher) Allowed(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("URL 不合法: %w", err)
	}
	return f.checkURL(u)
}

func (f *HTTPFetcher) checkURL(u *url.URL) error {
	if u == nil {
		return errors.New("空 URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("只允许 http(s)，拒绝 %q", u.Scheme)
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return errors.New("URL 缺少 host")
	}
	if !f.allowed[host] {
		return fmt.Errorf("域名不在白名单（请在 hosts 里声明）: %s", host)
	}
	return nil
}

// useCookie 判断当前 host 是否应该带上保存的 Cookie：
// 声明了 auth 的源按 auth.domains；没有 auth 的源只带 baseUrl 主机的（挑战 Cookie 也能复用）。
func (f *HTTPFetcher) useCookie(host string) bool {
	if f.cookieFn == nil {
		return false
	}
	if f.auth != nil {
		return authHost(host, f.auth, f.baseHost)
	}
	return strings.EqualFold(host, f.baseHost)
}
func (f *HTTPFetcher) Get(ctx context.Context, rawURL string, headers map[string]string) (out []byte, err error) {
	defer func() { f.recordRequest(err) }()
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if err := f.checkURL(u); err != nil {
		return nil, err
	}
	// 浏览器渲染 / TLS 指纹走独立实现；普通路径继续下面的重试循环。
	if f.render == "browser" {
		return f.getRendered(ctx, u, headers)
	}
	if f.tlsProfile != "" {
		return f.getTLS(ctx, u, headers)
	}
	// 单次尝试的超时由 client.Timeout 控制，失败重试会重新计时。

	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", f.ua)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if err := f.limiter.Wait(ctx, u.Hostname()); err != nil {
			return nil, err
		}
		// 登录 Cookie：只注入到 auth.domains（缺省为 baseUrl 及其子域）
		if f.useCookie(u.Hostname()) {
			if c := sanitizeCookie(f.cookieFn()); c != "" && req.Header.Get("Cookie") == "" {
				req.Header.Set("Cookie", c)
			}
		}
		resp, err := f.client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = fmt.Errorf("%w: %v", ErrNetwork, err)
			if attempt == 0 {
				time.Sleep(300 * time.Millisecond)
				continue // 站点偶发慢响应，重试一次
			}
			return nil, lastErr
		}
		if resp.StatusCode >= 400 {
			snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			_ = resp.Body.Close()
			// 挑战/拦截页：能开浏览器就用浏览器兜底，否则明确报错。
			if looksLikeChallenge(resp.StatusCode, snippet) {
				if b, berr := f.browserFallback(ctx, u, headers); berr == nil {
					return b, nil
				} else {
					return nil, berr
				}
			}
			// Cloudflare / 站点限流：429、503 退避后重试，避免把整轮榜单测试判死
			if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) && attempt < 3 {
				f.limiter.Penalize()
				delay := retryDelay(resp, attempt)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(delay):
				}
				continue
			}
			return nil, fmt.Errorf("HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
		}
		b, rerr := readBody(resp.Body, f.maxBytes)
		_ = resp.Body.Close()
		if rerr != nil {
			lastErr = fmt.Errorf("%w: %v", ErrNetwork, rerr)
			if attempt == 0 {
				continue
			}
			return nil, lastErr
		}
		// 有些站点首次只回 204 + 会话 Cookie；同一 client 重试一次即可拿到正文。
		if len(b) < 100 && attempt == 0 {
			lastErr = fmt.Errorf("响应过短（%d 字节）", len(b))
			time.Sleep(250 * time.Millisecond)
			continue
		}
		// 200 也可能是挑战页（"Just a moment..."），识别到就走浏览器兜底。
		if looksLikeChallenge(resp.StatusCode, b) {
			return f.browserFallback(ctx, u, headers)
		}
		f.limiter.Reward()
		return b, nil
	}
	return nil, lastErr
}

// ProbeMedia 只取媒体响应的 Content-Type 和开头字节，用来判断地址是否真的是视频。
// 用 Range: bytes=0-0，不下载正片；网络错误交给调用方决定是否继续信任原地址。
func (f *HTTPFetcher) ProbeMedia(ctx context.Context, rawURL string) (string, []byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", nil, err
	}
	if err := f.checkURL(u); err != nil {
		return "", nil, err
	}
	if err := f.limiter.Wait(ctx, u.Hostname()); err != nil {
		return "", nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", f.ua)
	req.Header.Set("Range", "bytes=0-0")
	if f.useCookie(u.Hostname()) {
		if c := sanitizeCookie(f.cookieFn()); c != "" {
			req.Header.Set("Cookie", c)
		}
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		return resp.Header.Get("Content-Type"), nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	head, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return resp.Header.Get("Content-Type"), head, nil
}

// browserFallback 用真实浏览器再过一次；失败时返回带 ErrChallenge 的错误。
func (f *HTTPFetcher) browserFallback(ctx context.Context, u *url.URL, headers map[string]string) ([]byte, error) {
	if f.render == "browser" {
		return nil, fmt.Errorf("%w: %s（浏览器渲染后仍是挑战页）", ErrChallenge, u.String())
	}
	b, err := f.getRendered(ctx, u, headers)
	if err != nil {
		return nil, fmt.Errorf("%w: %s（浏览器兜底失败: %v）", ErrChallenge, u.String(), err)
	}
	if looksLikeChallenge(http.StatusOK, b) {
		return nil, fmt.Errorf("%w: %s（浏览器渲染后仍是挑战页）", ErrChallenge, u.String())
	}
	return b, nil
}

// rateLimit 取解析器声明的同域最小请求间隔（默认 200ms，最低 20ms）。
func rateLimit(p *Package) time.Duration {
	ms := p.Defaults.RateLimitMs
	if ms <= 0 {
		ms = 200
	}
	if ms < 20 {
		ms = 20
	}
	if ms > 5000 {
		ms = 5000
	}
	return time.Duration(ms) * time.Millisecond
}

// retryDelay 优先用 Retry-After，其次 1s/2s/3s 退避；最多等 20 秒。
func retryDelay(resp *http.Response, attempt int) time.Duration {
	if resp != nil {
		if v := strings.TrimSpace(resp.Header.Get("Retry-After")); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				d := time.Duration(n) * time.Second
				if d > 20*time.Second {
					d = 20 * time.Second
				}
				return d
			}
		}
	}
	return time.Duration(attempt+1) * time.Second
}

// hostLimiter 给同一 host 的请求加最小间隔；遇到 429/503 会自适应放慢，成功后慢慢恢复。
type hostLimiter struct {
	mu       sync.Mutex
	next     map[string]time.Time
	base     time.Duration
	interval time.Duration
}

func newHostLimiter(interval time.Duration) *hostLimiter {
	return &hostLimiter{next: map[string]time.Time{}, base: interval, interval: interval}
}

// Penalize 遇到限流时把间隔翻倍（上限 2s）。
func (l *hostLimiter) Penalize() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.interval <= 0 {
		return
	}
	l.interval *= 2
	if l.interval > 2*time.Second {
		l.interval = 2 * time.Second
	}
}

// Reward 成功一次就把间隔慢慢降回基础值。
func (l *hostLimiter) Reward() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.interval <= l.base {
		return
	}
	l.interval = l.interval * 9 / 10
	if l.interval < l.base {
		l.interval = l.base
	}
}

// Interval 返回当前的同域间隔（观测用）。
func (l *hostLimiter) Interval() time.Duration {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.interval
}

func (l *hostLimiter) Wait(ctx context.Context, host string) error {
	if l == nil || l.interval <= 0 || isLocalHost(host) {
		return nil
	}
	l.mu.Lock()
	now := time.Now()
	next := l.next[host]
	if next.Before(now) {
		next = now
	}
	wait := next.Sub(now)
	l.next[host] = next.Add(l.interval)
	l.mu.Unlock()
	if wait <= 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func isLocalHost(host string) bool {
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// readBody 读到 </html> 就停：有些站点发完正文却不关连接，ReadAll 会一直等。
func readBody(r io.Reader, maxBytes int64) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 32*1024)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
			if int64(buf.Len()) > maxBytes {
				return nil, fmt.Errorf("响应超过 %d 字节上限", maxBytes)
			}
			if buf.Len() > 2048 {
				b := buf.Bytes()
				tail := b
				if len(tail) > 4096 {
					tail = tail[len(tail)-4096:]
				}
				if bytes.Contains(bytes.ToLower(tail), []byte("</html>")) {
					return buf.Bytes(), nil
				}
			}
		}
		if err == io.EOF {
			return buf.Bytes(), nil
		}
		if err != nil {
			return buf.Bytes(), err
		}
	}
}

// FixtureFetcher 用本地样本回放，供单元测试使用。
type FixtureFetcher struct {
	ListURL string
	List    []byte
	Detail  []byte
	// PostURL/PostResponse 用于回放第三方解析接口（如 pektino 的 X 链接解析）。
	PostURL      string
	PostResponse []byte
}

// Get 按 URL 返回样本：列表页优先，其余视为详情页。
func (f *FixtureFetcher) Get(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	if f.ListURL != "" && rawURL == f.ListURL && f.List != nil {
		return f.List, nil
	}
	if f.Detail != nil {
		return f.Detail, nil
	}
	if f.List != nil {
		return f.List, nil
	}
	return nil, fmt.Errorf("fixture 没有对应响应: %s", rawURL)
}

// Post 回放解析接口的 POST 响应。
func (f *FixtureFetcher) Post(ctx context.Context, rawURL string, headers map[string]string, body string) ([]byte, error) {
	if f.PostResponse == nil {
		return nil, fmt.Errorf("fixture 没有 POST 响应: %s", rawURL)
	}
	return f.PostResponse, nil
}

// effectiveProxy 返回本次实际会用的代理：显式设置优先，其次是系统代理。
func effectiveProxy(p *Package, proxyFn func() netproxy.Config) netproxy.Effective {
	if strings.EqualFold(p.Defaults.Proxy, "none") {
		return netproxy.Config{Mode: "none"}.Effective()
	}
	cfg := netproxy.Config{}
	if proxyFn != nil {
		cfg = proxyFn()
	}
	return cfg.Effective()
}

// isProxyAddr 判断这次拨号是不是在连本地代理。
func isProxyAddr(addr string, eff netproxy.Effective) bool {
	for _, pu := range []*url.URL{eff.HTTP, eff.HTTPS} {
		if pu != nil && netproxy.IsProxyAddr(addr, pu) {
			return true
		}
	}
	return false
}

// ---------- 登录凭据 ----------

func authHost(host string, a *Auth, baseHost string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	if len(a.Domains) == 0 {
		return host == baseHost || strings.HasSuffix(host, "."+baseHost)
	}
	for _, d := range a.Domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func sanitizeCookie(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.TrimSpace(v)
}

// ---------- 网络边界 ----------

func safeDial(ctx context.Context, d *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", host, err)
	}
	var chosen net.IP
	// 优先 IPv4：国内网络里 IPv6 经常没有路由
	for _, ip := range ips {
		if ip.IP.To4() != nil && !isPrivateIP(ip.IP) {
			chosen = ip.IP
			break
		}
	}
	if chosen == nil {
		for _, ip := range ips {
			if !isPrivateIP(ip.IP) {
				chosen = ip.IP
				break
			}
		}
	}
	if chosen == nil {
		return nil, fmt.Errorf("拒绝访问内网地址: %s", host)
	}
	return d.DialContext(ctx, network, net.JoinHostPort(chosen.String(), port))
}

var cgnat = mustCIDR("100.64.0.0/10")

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

func isPrivateIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
		cgnat.Contains(ip)
}
