package rule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/extractor"
	"github.com/OOPQ/reelkeep/internal/jsonx"
	"github.com/OOPQ/reelkeep/internal/secrets"
	"github.com/OOPQ/reelkeep/internal/source"
)

// ErrExists 表示同 id 的源已存在且要求覆盖
var ErrExists = errors.New("同 id 的源已存在")

const maxImportBytes = 256 << 10

// Item 理器里的为包
type Item struct {
	Pkg         *Package
	Enabled     bool
	Path        string
	InstalledAt string
	LastRunAt   string
	LastRunOK   bool
	LastError   string
}

// ItemView 昻 UI 的快照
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
	Runtime        string        `json:"runtime,omitempty"`
	ProcessStatus  string        `json:"processStatus,omitempty"`
	Path           string        `json:"path"`
	InstalledAt    string        `json:"installedAt,omitempty"`
	LastRunAt      string        `json:"lastRunAt,omitempty"`
	LastRunOK      bool          `json:"lastRunOk"`
	LastError      string        `json:"lastError,omitempty"`
	AuthType       string        `json:"authType,omitempty"`
	AuthConfigured bool          `json:"authConfigured"`
	AuthUpdatedAt  string        `json:"authUpdatedAt,omitempty"`
	LoginURL       string        `json:"loginUrl,omitempty"`
	CheckURL       string        `json:"checkUrl,omitempty"`
	Tier           string        `json:"tier,omitempty"`
	Replacement    string        `json:"replacement,omitempty"`
	Deprecated     bool          `json:"deprecated,omitempty"`
}

type indexFile struct {
	Items []indexItem `json:"items"`
}

type indexItem struct {
	ID          string `json:"id"`
	Enabled     bool   `json:"enabled"`
	InstalledAt string `json:"installedAt,omitempty"`
	LastRunAt   string `json:"lastRunAt,omitempty"`
	LastRunOK   bool   `json:"lastRunOk,omitempty"`
	LastError   string `json:"lastError,omitempty"`
}

// Manager 负责外部源包的安装启用删除和近运行状态
type Manager struct {
	dir     string
	reg     *source.Registry
	secrets *secrets.Store

	mu       sync.Mutex
	items    map[string]*Item
	native   map[string]*NativeSource
	builtins []*Package
	builtin  map[string]bool
	proxy    string
}

// NewManager 创建管理噼不会臊加载）
func NewManager(dir string, reg *source.Registry) *Manager {
	return &Manager{
		dir:     dir,
		reg:     reg,
		items:   map[string]*Item{},
		native:  map[string]*NativeSource{},
		builtin: map[string]bool{},
		secrets: secrets.New(filepath.Join(filepath.Dir(dir), "secrets")),
	}
}

// SetBuiltins installs parsers compiled into the application. They are loaded
// before on-disk source packages; files using the same ID are ignored.
func (m *Manager) SetBuiltins(pkgs []*Package) error {
	seen := map[string]bool{}
	normalized := make([]*Package, 0, len(pkgs))
	for _, p := range pkgs {
		if p == nil {
			return errors.New("内置源包为空")
		}
		p.path = ""
		p.normalize()
		if errs := p.Validate(); len(errs) > 0 {
			return fmt.Errorf("内置源 %s: %w", p.ID, errors.Join(errs...))
		}
		key := strings.ToLower(p.ID)
		if seen[key] {
			return fmt.Errorf("内置源 id 重复: %s", p.ID)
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

func (m *Manager) IsBuiltin(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.builtin[strings.ToLower(id)]
}

// Proxy 返回当前显式代理（供抓取器动态取）
func (m *Manager) Proxy() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.proxy
}

// SetProxy 更新显式代理；已创建的抓取器会在下一次求时生效
func (m *Manager) SetProxy(p string) {
	m.mu.Lock()
	m.proxy = strings.TrimSpace(p)
	m.mu.Unlock()
}

func (m *Manager) index() indexFile {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := indexFile{}
	ids := make([]string, 0, len(m.items))
	for id := range m.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		it := m.items[id]
		out.Items = append(out.Items, indexItem{
			ID: it.Pkg.ID, Enabled: it.Enabled, InstalledAt: it.InstalledAt,
			LastRunAt: it.LastRunAt, LastRunOK: it.LastRunOK, LastError: it.LastError,
		})
	}
	return out
}

func (m *Manager) saveIndex() error {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	idx := m.index()
	b, _ := json.MarshalIndent(idx, "", "  ")
	tmp := filepath.Join(m.dir, ".sources.index.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(m.dir, "sources.index.json"))
}

func (m *Manager) readIndex() map[string]indexItem {
	out := map[string]indexItem{}
	b, err := os.ReadFile(filepath.Join(m.dir, "sources.index.json"))
	if err != nil {
		return out
	}
	var idx indexFile
	if jsonx.Unmarshal(b, &idx) != nil {
		return out
	}
	for _, it := range idx.Items {
		out[strings.ToLower(it.ID)] = it
	}
	return out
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

// saveBrowserCookies 合并浏览器带回来的 Cookie（同名覆盖），有变化才落盘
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

// mergeCookie 合并两个 Cookie 头，保留先出现的锡序，同名以后者为准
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

// cookie 读取该源保存的 Cookie（没有就是空串）
func (m *Manager) cookie(id string) string {
	rec, ok, err := m.secrets.Get(strings.ToLower(id))
	if err != nil || !ok {
		return ""
	}
	return rec.Cookie
}

// Cookie 对暴露当前 Cookie（下载器注入甼
func (m *Manager) Cookie(id string) string { return m.cookie(id) }

// LoadAll 加载内置源和盽下的外部源包，并按索引恢复启用状态
func (m *Manager) LoadAll() []error {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return []error{err}
	}
	idx := m.readIndex()
	external, errs := LoadDir(m.dir)

	m.mu.Lock()
	builtins := append([]*Package{}, m.builtins...)
	for _, ns := range m.native {
		ns.host.Close()
	}
	m.native = map[string]*NativeSource{}
	m.items = map[string]*Item{}
	m.mu.Unlock()

	pkgs := make([]*Package, 0, len(builtins)+len(external))
	pkgs = append(pkgs, builtins...)
	for _, p := range external {
		if m.IsBuiltin(p.ID) {
			continue
		}
		pkgs = append(pkgs, p)
	}

	for _, p := range pkgs {
		st, ok := idx[strings.ToLower(p.ID)]
		enabled := true
		installedAt := time.Now().Format("2006-01-02 15:04:05")
		lastAt, lastOK, lastErr := "", false, ""
		if ok {
			enabled = st.Enabled
			if st.InstalledAt != "" {
				installedAt = st.InstalledAt
			}
			lastAt, lastOK, lastErr = st.LastRunAt, st.LastRunOK, st.LastError
		}
		if p.Origin() == "builtin" {
			installedAt = ""
		}
		it := &Item{
			Pkg: p, Enabled: enabled, Path: p.Path(), InstalledAt: installedAt,
			LastRunAt: lastAt, LastRunOK: lastOK, LastError: lastErr,
		}
		m.mu.Lock()
		m.items[strings.ToLower(p.ID)] = it
		m.mu.Unlock()
		if enabled {
			if err := m.register(p); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", p.ID, err))
				continue
			}
		}
	}
	return errs
}

// Close 关闭所有 native extractor 子进程
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, ns := range m.native {
		ns.host.Close()
		delete(m.native, id)
	}
}

func (m *Manager) unregister(id string) {
	m.reg.Remove(id)
	m.reg.RemoveList(id)
	m.mu.Lock()
	if ns := m.native[strings.ToLower(id)]; ns != nil {
		ns.host.Close()
		delete(m.native, strings.ToLower(id))
	}
	m.mu.Unlock()
}

func (m *Manager) register(p *Package) error {
	m.unregister(p.ID)
	if p.Extractor != nil {
		command, err := m.extractorCommand(p)
		if err != nil {
			return err
		}
		host := extractor.NewHost(command, p.Extractor.Args, filepath.Dir(p.Path()))
		ns := NewNativeSource(p, host)
		m.mu.Lock()
		m.native[strings.ToLower(p.ID)] = ns
		m.mu.Unlock()
		m.reg.Add(p.Manifest(), ns)
		m.reg.AddList(p.ID, ns)
		return nil
	}
	f, err := m.fetcher(p)
	if err != nil {
		return err
	}
	m.reg.Add(p.Manifest(), New(p, f))
	return nil
}

func (m *Manager) extractorCommand(p *Package) (string, error) {
	cmd := strings.TrimSpace(p.Extractor.Command)
	if cmd == "" {
		return "", fmt.Errorf("extractor command 为空")
	}
	if !filepath.IsAbs(cmd) {
		cmd = filepath.Join(filepath.Dir(p.Path()), filepath.FromSlash(cmd))
	}
	if _, err := os.Stat(cmd); err != nil {
		return "", fmt.Errorf("extractor 不存在: %s", cmd)
	}
	return cmd, nil
}

// List 返回全部已安装源（含禁用的）
func (m *Manager) List() []ItemView {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.items))
	for id := range m.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]ItemView, 0, len(ids))
	for _, id := range ids {
		it := m.items[id]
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
		hasAuth, authAt := m.secrets.Info(p.ID)
		tier, replacement, deprecated := "legacy", "", false
		if p.Extractor != nil {
			tier = "native"
		}
		if man, ok := m.reg.Manifest(p.ID); ok {
			if man.Tier != "" {
				tier = man.Tier
			}
			replacement = man.Replacement
			deprecated = man.Deprecated
		}
		runtimeName := "declarative"
		processStatus := ""
		if p.Extractor != nil {
			runtimeName = p.Extractor.Runtime
			if ns := m.native[strings.ToLower(p.ID)]; ns != nil {
				processStatus = ns.host.Status()
			}
		}
		if p.Origin() == "builtin" {
			tier = "builtin"
		}
		out = append(out, ItemView{
			ID: p.ID, Name: p.Name, Version: p.Version, Author: p.Author,
			Description: p.Description, BaseURL: p.BaseURL, Hosts: hosts,
			Capabilities: p.Capabilities, Ranks: ranks, Enabled: it.Enabled,
			Origin: p.Origin(), Runtime: runtimeName, ProcessStatus: processStatus, Path: it.Path, InstalledAt: it.InstalledAt,
			LastRunAt: it.LastRunAt, LastRunOK: it.LastRunOK, LastError: it.LastError,
			AuthType: authType, AuthConfigured: hasAuth, AuthUpdatedAt: authAt,
			LoginURL: loginURL, CheckURL: checkURL,
			Tier: tier, Replacement: replacement, Deprecated: deprecated,
		})
	}
	return out
}

// Package 按 id 取源包
func (m *Manager) Package(id string) (*Package, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.items[strings.ToLower(id)]
	if !ok {
		return nil, false
	}
	return it.Pkg, true
}

// Import 校验并安装一为包同 id 存在时需 overwrite
func (m *Manager) Import(data []byte, overwrite bool) (*Package, error) {
	if len(data) == 0 {
		return nil, errors.New("内容为空")
	}
	if len(data) > maxImportBytes {
		return nil, fmt.Errorf("源包超过 %d KB 上限", maxImportBytes/1024)
	}
	p, err := Parse(data, "")
	if err != nil {
		return nil, err
	}
	// 不允许覆盖已有原生实现或编译进程序的内置解析器，否则会被同名外部源静默替换。
	if m.reg.HasBuiltin(p.ID) || m.IsBuiltin(p.ID) {
		return nil, fmt.Errorf("源 id %q 已有内置实现，请换一个 id", p.ID)
	}

	m.mu.Lock()
	prev, exists := m.items[strings.ToLower(p.ID)]
	enabled := true
	installedAt := time.Now().Format("2006-01-02 15:04:05")
	if exists {
		if !overwrite {
			m.mu.Unlock()
			return nil, fmt.Errorf("%w：%s（如需升级请勾选覆盖）", ErrExists, p.ID)
		}
		enabled = prev.Enabled
		installedAt = prev.InstalledAt
	}
	m.mu.Unlock()

	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return nil, err
	}
	dest := filepath.Join(m.dir, p.ID+".json")
	if exists {
		if old, err := os.ReadFile(dest); err == nil {
			_ = os.WriteFile(dest+".bak", old, 0o644)
		}
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, jsonx.Clean(data), 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return nil, err
	}
	p.path = dest

	it := &Item{Pkg: p, Enabled: enabled, Path: dest, InstalledAt: installedAt}
	if exists {
		it.LastRunAt, it.LastRunOK, it.LastError = prev.LastRunAt, prev.LastRunOK, prev.LastError
	}
	m.mu.Lock()
	m.items[strings.ToLower(p.ID)] = it
	m.mu.Unlock()

	if enabled {
		if err := m.register(p); err != nil {
			return nil, err
		}
	} else {
		m.unregister(p.ID)
	}
	if err := m.saveIndex(); err != nil {
		return nil, err
	}
	return p, nil
}

// SetEnabled 吔/禁用为
func (m *Manager) SetEnabled(id string, on bool) error {
	key := strings.ToLower(id)
	m.mu.Lock()
	it, ok := m.items[key]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("没有这个源：%s", id)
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
	return m.saveIndex()
}

// Remove 删除为（只删入目录里的文件）
func (m *Manager) Remove(id string) error {
	key := strings.ToLower(id)
	m.mu.Lock()
	it, ok := m.items[key]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("没有这个源：%s", id)
	}
	if it.Pkg.Origin() == "builtin" || m.builtin[key] {
		m.mu.Unlock()
		return fmt.Errorf("内置源不能删除：%s", id)
	}
	path := it.Path
	delete(m.items, key)
	m.mu.Unlock()

	m.unregister(it.Pkg.ID)
	if path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return m.saveIndex()
}

// Export 返回源包原始 JSON（用于备份/分享）
func (m *Manager) Export(id string) ([]byte, error) {
	m.mu.Lock()
	it, ok := m.items[strings.ToLower(id)]
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("没有这个源：%s", id)
	}
	if it.Path == "" {
		return json.MarshalIndent(it.Pkg, "", "  ")
	}
	b, err := os.ReadFile(it.Path)
	if err != nil {
		return nil, err
	}
	return jsonx.Clean(b), nil
}

// RecordResult 记录最近一次抓取结果（UI 用来显示成功率/错误）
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
	_ = m.saveIndex()
}

// NewFetcher 给上层（测试/预）创建带登录态的抓取器
func (m *Manager) NewFetcher(p *Package) (Fetcher, error) { return m.fetcher(p) }

// HasAuth 判断某个源是否已保存凍
func (m *Manager) HasAuth(id string) bool {
	has, _ := m.secrets.Info(strings.ToLower(id))
	return has
}

// SetAuth 保存该源的登录 Cookie（加密落盘）
func (m *Manager) SetAuth(id, cookie string) error {
	p, ok := m.Package(id)
	if !ok {
		return fmt.Errorf("没有这个源：%s", id)
	}
	if p.Auth == nil {
		return fmt.Errorf("源 %s 不需要登录", id)
	}
	return m.secrets.Save(p.ID, cookie)
}

// ClearAuth 清除源保存的 Cookie
func (m *Manager) ClearAuth(id string) error {
	p, ok := m.Package(id)
	if !ok {
		return fmt.Errorf("没有这个源：%s", id)
	}
	return m.secrets.Delete(p.ID)
}

// TestAuth 用已保存 Cookie 请求检测页，判断登录是否仍然有效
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
