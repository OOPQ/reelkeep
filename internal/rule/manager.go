package rule

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/jsonx"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	"github.com/OOPQ/reelkeep/internal/secrets"
	"github.com/OOPQ/reelkeep/internal/source"
)

// Item 是管理器里的一个内置解析器及其运行状态。
type Item struct {
	Pkg       *Package
	Enabled   bool
	LastRunAt string
	LastRunOK bool
	LastError string
	// LastLatencyMs/HealthAt 记录最近一次健康检查。
	LastLatencyMs int64
	HealthAt      string
}

// ItemView 是提供给 UI 的内置解析器快照。
type ItemView struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Version        string        `json:"version"`
	Author         string        `json:"author,omitempty"`
	Description    string        `json:"description,omitempty"`
	BaseURL        string        `json:"baseUrl"`
	Hosts          []string      `json:"hosts"`
	Capabilities   []string      `json:"capabilities"`
	Ranks          []source.Rank `json:"ranks"`
	Enabled        bool          `json:"enabled"`
	Origin         string        `json:"origin"`
	LastRunAt      string        `json:"lastRunAt,omitempty"`
	LastRunOK      bool          `json:"lastRunOk"`
	LastError      string        `json:"lastError,omitempty"`
	AuthType       string        `json:"authType,omitempty"`
	AuthConfigured bool          `json:"authConfigured"`
	AuthUpdatedAt  string        `json:"authUpdatedAt,omitempty"`
	LoginURL       string        `json:"loginUrl,omitempty"`
	CheckURL       string        `json:"checkUrl,omitempty"`
	// DownloadModes 是该源能产出的下载方式（http/hls/ytdlp）。
	DownloadModes []string `json:"downloadModes,omitempty"`
	// IncrementalDays 是增量窗口；0 表示用应用默认值。
	IncrementalDays int `json:"incrementalDays,omitempty"`
	// Stats 是进程内请求计数（重启清零）。
	Stats SourceStats `json:"stats"`
	// LastLatencyMs/HealthAt 来自最近一次健康检查。
	LastLatencyMs int64  `json:"lastLatencyMs,omitempty"`
	HealthAt      string `json:"healthAt,omitempty"`
}

// stateFile 只保存内置解析器的启停和最近运行结果。
type stateFile struct {
	Items []stateItem `json:"items"`
}

type stateItem struct {
	ID            string `json:"id"`
	Enabled       bool   `json:"enabled"`
	LastRunAt     string `json:"lastRunAt,omitempty"`
	LastRunOK     bool   `json:"lastRunOk,omitempty"`
	LastError     string `json:"lastError,omitempty"`
	LastLatencyMs int64  `json:"lastLatencyMs,omitempty"`
	HealthAt      string `json:"healthAt,omitempty"`
}

// Manager 负责管理编译进程序的内置解析器。
type Manager struct {
	statePath string
	reg       *source.Registry
	secrets   *secrets.Store

	mu       sync.Mutex
	items    map[string]*Item
	builtins []*Package
	builtin  map[string]bool
	proxy    netproxy.Config
}

// NewManager 创建管理器；statePath 指向全局状态文件（与项目无关）。
func NewManager(statePath string, reg *source.Registry) *Manager {
	if reg == nil {
		reg = source.EmptyRegistry()
	}
	return &Manager{
		statePath: statePath,
		reg:       reg,
		items:     map[string]*Item{},
		builtin:   map[string]bool{},
		secrets:   secrets.New(filepath.Join(filepath.Dir(statePath), "secrets")),
	}
}

// SetBuiltins installs parsers compiled into the application.
func (m *Manager) SetBuiltins(pkgs []*Package) error {
	seen := map[string]bool{}
	normalized := make([]*Package, 0, len(pkgs))
	for _, p := range pkgs {
		if p == nil {
			return fmt.Errorf("内置解析器为空")
		}
		p.normalize()
		if errs := p.Validate(); len(errs) > 0 {
			return fmt.Errorf("内置解析器 %s: %w", p.ID, joinErrors(errs))
		}
		key := strings.ToLower(p.ID)
		if seen[key] {
			return fmt.Errorf("内置解析器 id 重复: %s", p.ID)
		}
		seen[key] = true
		normalized = append(normalized, p)
	}
	m.mu.Lock()
	m.builtins = normalized
	m.builtin = seen
	m.mu.Unlock()
	return nil
}

// Proxy 返回当前代理设置（供抓取器动态取）。
func (m *Manager) Proxy() netproxy.Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.proxy
}

// SetProxy 更新代理模式；已创建的抓取器会在下一次请求时生效。
func (m *Manager) SetProxy(p netproxy.Config) {
	m.mu.Lock()
	m.proxy = p
	m.mu.Unlock()
}

func (m *Manager) fetcher(p *Package) (Fetcher, error) {
	f, err := NewHTTPFetcher(p, m.Proxy)
	if err != nil {
		return nil, err
	}
	f.SetCookieProvider(func() string { return m.cookie(p.ID) })
	// 浏览器渲染拿到的 Cookie 写回凭据，后续 HTTP 请求直接复用。
	f.SetCookieSink(func(cookie string) { m.saveBrowserCookies(p.ID, cookie) })
	return f, nil
}

// saveBrowserCookies 合并浏览器带回来的 Cookie（同名覆盖），有变化才落盘。
func (m *Manager) saveBrowserCookies(id, cookie string) {
	if strings.TrimSpace(cookie) == "" {
		return
	}
	cur := m.cookie(id)
	merged := mergeCookie(cur, cookie)
	if merged == cur {
		return
	}
	_ = m.secrets.Save(strings.ToLower(id), merged)
}

// mergeCookie 合并两个 Cookie 头，保留先出现的顺序，同名以后者为准。
func mergeCookie(current, incoming string) string {
	kv := map[string]string{}
	var order []string
	add := func(s string) {
		for _, part := range strings.Split(s, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			i := strings.Index(part, "=")
			if i <= 0 {
				continue
			}
			k := strings.TrimSpace(part[:i])
			v := part[i+1:]
			if _, ok := kv[k]; !ok {
				order = append(order, k)
			}
			kv[k] = v
		}
	}
	add(current)
	add(incoming)
	parts := make([]string, 0, len(order))
	for _, k := range order {
		parts = append(parts, k+"="+kv[k])
	}
	return strings.Join(parts, "; ")
}

// cookie 读取该源保存的 Cookie（没有就是空串）。
func (m *Manager) cookie(id string) string {
	rec, ok, err := m.secrets.Get(strings.ToLower(id))
	if err != nil || !ok {
		return ""
	}
	return rec.Cookie
}

// Cookie 对外暴露当前 Cookie（下载器注入）。
func (m *Manager) Cookie(id string) string { return m.cookie(id) }

// LoadAll 加载内置解析器，并按状态文件恢复启用状态。
func (m *Manager) LoadAll() []error {
	if m.statePath == "" {
		return []error{fmt.Errorf("内置解析器状态路径为空")}
	}
	if err := os.MkdirAll(filepath.Dir(m.statePath), 0o755); err != nil {
		return []error{err}
	}
	state := m.readState()

	m.mu.Lock()
	builtins := append([]*Package{}, m.builtins...)
	m.items = map[string]*Item{}
	m.mu.Unlock()

	var errs []error
	for _, p := range builtins {
		st, ok := state[strings.ToLower(p.ID)]
		enabled := true
		lastAt, lastOK, lastErr := "", false, ""
		var latency int64
		healthAt := ""
		if ok {
			enabled = st.Enabled
			lastAt, lastOK, lastErr = st.LastRunAt, st.LastRunOK, st.LastError
			latency, healthAt = st.LastLatencyMs, st.HealthAt
		}
		it := &Item{
			Pkg: p, Enabled: enabled,
			LastRunAt: lastAt, LastRunOK: lastOK, LastError: lastErr,
			LastLatencyMs: latency, HealthAt: healthAt,
		}
		m.mu.Lock()
		m.items[strings.ToLower(p.ID)] = it
		m.mu.Unlock()
		if enabled {
			if err := m.register(p); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", p.ID, err))
			}
		}
	}
	return errs
}

func (m *Manager) unregister(id string) {
	m.reg.Remove(id)
	m.reg.RemoveList(id)
}

func (m *Manager) register(p *Package) error {
	m.unregister(p.ID)
	f, err := m.fetcher(p)
	if err != nil {
		return err
	}
	m.reg.Add(p.Manifest(), New(p, f))
	return nil
}

// List 返回全部内置解析器（含禁用的），附带登录凭据状态。
func (m *Manager) List() []ItemView { return m.list(true) }

// Catalog 返回内置解析器的静态元数据，不读取凭据；供 /api/state 的来源目录使用。
func (m *Manager) Catalog() []ItemView { return m.list(false) }

func (m *Manager) list(withAuth bool) []ItemView {
	m.mu.Lock()
	ids := make([]string, 0, len(m.items))
	for id := range m.items {
		ids = append(ids, id)
	}
	items := make([]*Item, 0, len(ids))
	for _, id := range ids {
		items = append(items, m.items[id])
	}
	m.mu.Unlock()
	sort.Slice(items, func(i, j int) bool {
		return strings.ToLower(items[i].Pkg.ID) < strings.ToLower(items[j].Pkg.ID)
	})

	out := make([]ItemView, 0, len(items))
	statsAll := StatsSnapshot()
	for _, it := range items {
		p := it.Pkg
		ranks := p.List.Ranks
		if ranks == nil {
			ranks = []source.Rank{}
		}
		hosts := append([]string{}, p.Hosts...)
		authType, loginURL := "", ""
		if p.Auth != nil {
			authType = p.Auth.Type
			loginURL = absoluteURL(p.BaseURL, p.Auth.LoginURL)
		}
		checkURL := ""
		if p.Auth != nil && p.Auth.Check != nil {
			checkURL = absoluteURL(p.BaseURL, subst(p.Auth.Check.URL, map[string]string{"baseUrl": p.BaseURL}))
		}
		hasAuth, authAt := false, ""
		if withAuth {
			hasAuth, authAt = m.secrets.Info(p.ID)
		}
		out = append(out, ItemView{
			ID: p.ID, Name: p.Name, Version: p.Version, Author: p.Author,
			Description: p.Description, BaseURL: p.BaseURL, Hosts: hosts,
			Capabilities: p.Capabilities, Ranks: ranks, Enabled: it.Enabled,
			Origin: "builtin", LastRunAt: it.LastRunAt, LastRunOK: it.LastRunOK, LastError: it.LastError,
			AuthType: authType, AuthConfigured: hasAuth, AuthUpdatedAt: authAt,
			LoginURL: loginURL, CheckURL: checkURL,
			DownloadModes:   p.Manifest().DownloadModes,
			IncrementalDays: p.List.IncrementalDays,
			Stats:           statsAll[p.ID], LastLatencyMs: it.LastLatencyMs, HealthAt: it.HealthAt,
		})
	}
	return out
}

// Package 按 id 取内置解析器。
func (m *Manager) Package(id string) (*Package, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.items[strings.ToLower(id)]
	if !ok {
		return nil, false
	}
	return it.Pkg, true
}

// SetEnabled 启用/禁用内置解析器。
func (m *Manager) SetEnabled(id string, on bool) error {
	key := strings.ToLower(id)
	m.mu.Lock()
	it, ok := m.items[key]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("没有这个内置解析器：%s", id)
	}
	it.Enabled = on
	pkg := it.Pkg
	m.mu.Unlock()

	if on {
		if err := m.register(pkg); err != nil {
			return err
		}
	} else {
		m.unregister(pkg.ID)
	}
	return m.saveState()
}

// RecordResult 记录最近一次抓取结果。
func (m *Manager) RecordResult(id string, runErr error) {
	key := strings.ToLower(id)
	m.mu.Lock()
	it, ok := m.items[key]
	if !ok {
		m.mu.Unlock()
		return
	}
	it.LastRunAt = time.Now().Format("2006-01-02 15:04:05")
	it.LastRunOK = runErr == nil
	if runErr != nil {
		it.LastError = runErr.Error()
	} else {
		it.LastError = ""
	}
	m.mu.Unlock()
	_ = m.saveState()
}

// RecordHealth 记录一次健康检查的延迟与时间；成功/失败由调用方决定是否展示。
func (m *Manager) RecordHealth(id string, latency time.Duration) {
	key := strings.ToLower(id)
	m.mu.Lock()
	it, ok := m.items[key]
	if !ok {
		m.mu.Unlock()
		return
	}
	it.LastLatencyMs = latency.Milliseconds()
	it.HealthAt = time.Now().Format("2006-01-02 15:04:05")
	m.mu.Unlock()
	_ = m.saveState()
}

// Item 返回单个内置解析器的快照。
func (m *Manager) Item(id string) (ItemView, bool) {
	for _, it := range m.List() {
		if strings.EqualFold(it.ID, id) {
			return it, true
		}
	}
	return ItemView{}, false
}

// NewFetcher 给上层（测试/预览）创建带登录态的抓取器。
func (m *Manager) NewFetcher(p *Package) (Fetcher, error) { return m.fetcher(p) }

// HasAuth 判断某个源是否已保存凭据。
func (m *Manager) HasAuth(id string) bool {
	has, _ := m.secrets.Info(strings.ToLower(id))
	return has
}

// SetAuth 保存该源的登录 Cookie（加密落盘）。
func (m *Manager) SetAuth(id, cookie string) error {
	p, ok := m.Package(id)
	if !ok {
		return fmt.Errorf("没有这个内置解析器：%s", id)
	}
	if p.Auth == nil {
		return fmt.Errorf("源 %s 不需要登录", id)
	}
	return m.secrets.Save(p.ID, cookie)
}

// ClearAuth 清除源保存的 Cookie。
func (m *Manager) ClearAuth(id string) error {
	p, ok := m.Package(id)
	if !ok {
		return fmt.Errorf("没有这个内置解析器：%s", id)
	}
	return m.secrets.Delete(p.ID)
}

// TestAuth 用已保存 Cookie 请求检测页，判断登录是否仍然有效。
func (m *Manager) TestAuth(ctx context.Context, id string) (bool, string, error) {
	p, ok := m.Package(id)
	if !ok || p.Auth == nil {
		return false, "", fmt.Errorf("源 %s 没有配置登录", id)
	}
	has, _ := m.secrets.Info(p.ID)
	if !has {
		return false, "还没有保存 Cookie", nil
	}
	if p.Auth.Check == nil {
		return true, "已保存 Cookie（该源没有配置登录检测地址）", nil
	}
	checkURL := absoluteURL(p.BaseURL, subst(p.Auth.Check.URL, map[string]string{"baseUrl": p.BaseURL}))
	f, err := m.fetcher(p)
	if err != nil {
		return false, "", err
	}
	body, err := f.Get(ctx, checkURL, p.Defaults.Headers)
	if err != nil {
		return false, "请求检测页失败: " + err.Error(), nil
	}
	s := string(body)
	if p.Auth.Check.LoggedOutContains != "" && strings.Contains(s, p.Auth.Check.LoggedOutContains) {
		return false, "未登录（页面出现未登录标记）", nil
	}
	if p.Auth.Check.LoggedInContains != "" {
		if strings.Contains(s, p.Auth.Check.LoggedInContains) {
			return true, "登录有效", nil
		}
		return false, "未检测到登录标记，Cookie 可能已过期", nil
	}
	return true, "检测页可访问（未配置登录标记）", nil
}

func (m *Manager) saveState() error {
	m.mu.Lock()
	ids := make([]string, 0, len(m.items))
	for id := range m.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := stateFile{Items: make([]stateItem, 0, len(ids))}
	for _, id := range ids {
		it := m.items[id]
		out.Items = append(out.Items, stateItem{
			ID: it.Pkg.ID, Enabled: it.Enabled,
			LastRunAt: it.LastRunAt, LastRunOK: it.LastRunOK, LastError: it.LastError,
			LastLatencyMs: it.LastLatencyMs, HealthAt: it.HealthAt,
		})
	}
	m.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(m.statePath), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	tmp := m.statePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, m.statePath)
}

// readState 读取新状态文件；首次升级时回退读取旧的 sources.index.json。
func (m *Manager) readState() map[string]stateItem {
	b, err := os.ReadFile(m.statePath)
	if err != nil && os.IsNotExist(err) {
		legacy := filepath.Join(filepath.Dir(m.statePath), "sources", "sources.index.json")
		b, err = os.ReadFile(legacy)
	}
	if err != nil {
		return map[string]stateItem{}
	}
	var st stateFile
	if jsonx.Unmarshal(b, &st) != nil {
		return map[string]stateItem{}
	}
	out := make(map[string]stateItem, len(st.Items))
	for _, it := range st.Items {
		out[strings.ToLower(it.ID)] = it
	}
	return out
}

func joinErrors(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	parts := make([]string, 0, len(errs))
	for _, err := range errs {
		if err != nil {
			parts = append(parts, err.Error())
		}
	}
	return fmt.Errorf("%s", strings.Join(parts, "; "))
}
