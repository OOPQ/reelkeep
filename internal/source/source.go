// Package source 是多源适配器的注册表。
//
// 设计要点（与旧版的差异）：
//   - 能力用字符串声明，与 sources.json 一致；具体能力用可选接口协商
//     （Detailer / Coverer / DownloadResolver），下载器不按源名分支。
//   - 注册表只注册构造函数；启用/顺序/榜单仍由 configs/sources.json 控制，
//     加源或关源不需要改代码。
package source

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/OOPQ/reelkeep/internal/jsonx"
	"github.com/OOPQ/reelkeep/internal/model"
)

// 能力名（与 sources.json 的 capabilities 对应）。
const (
	CapScrape   = "scrape"
	CapDetail   = "detail"
	CapCover    = "cover"
	CapDownload = "download"
)

// Rank 是一个榜单/分类。
type Rank struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Group string `json:"group,omitempty"`
	Path  string `json:"path,omitempty"`
}

// Manifest 是 sources.json / 内置解析器对外暴露的一份描述（/api/state 的 sources 字段）。
type Manifest struct {
	Key           string   `json:"key"`
	Name          string   `json:"name"`
	File          string   `json:"-"`
	Enabled       bool     `json:"-"`
	Order         int      `json:"-"`
	Origin        string   `json:"origin,omitempty"` // builtin | imported
	AuthType      string   `json:"authType,omitempty"`
	Capabilities  []string `json:"capabilities"`
	SiteURL       string   `json:"siteUrl"`
	PageSize      int      `json:"pageSize"`
	SupportsPages bool     `json:"supportsPages"`
	Incremental   bool     `json:"incremental"`
	Ranks         []Rank   `json:"ranks"`
	// LinkMatch 是链接抓取时的归类依据：正则命中则优先用这个源。
	LinkMatch []string `json:"linkMatch,omitempty"`
	// LinkHosts 是额外的链接归类域名（比如 pektino 源也接 X/Twitter 链接）。
	LinkHosts []string `json:"linkHosts,omitempty"`
	// Provider 是该源产出的 provider（缺省用 key）；Tier 用于旧源分级。
	Provider    string `json:"provider,omitempty"`
	Tier        string `json:"tier,omitempty"`
	Replacement string `json:"replacement,omitempty"`
	Deprecated  bool   `json:"deprecated,omitempty"`
	// ListURL/ListLimit 让配置里的 yt-dlp 列表源无需写代码即可注册。
	ListURL   string `json:"listUrl,omitempty"`
	ListLimit int    `json:"listLimit,omitempty"`
	// DownloadModes 是该源能产出的下载方式（http/hls/ytdlp），用于 UI 与诊断。
	DownloadModes []string `json:"downloadModes,omitempty"`
	// IncrementalDays 是增量抓取窗口；0 表示使用应用默认值。
	IncrementalDays int `json:"incrementalDays,omitempty"`
}

// ScrapeRequest 是一次抓取的参数（对应旧版 options）。
type ScrapeRequest struct {
	Rank  string
	Pages []int
	Limit int
	// Skip 跳过前面的条目数（范围抓取用，如第 300–400 条 => Skip=299, Limit=102）。
	Skip        int
	Threads     int
	PageSize    int
	Incremental bool
	FreshDays   int
	URL         string
	HD          bool
	Progress    func(phase string, done, total int)
	// KnownTokens 里的 token 视为「最近抓过」，跳过详情页，只保留列表字段。
	KnownTokens map[string]bool
	// DetailWorkers 覆盖解析器里的详情并发数（0 = 用解析器默认）。
	DetailWorkers int
	// Report 收集本轮诊断（可为 nil）。
	Report *ScrapeReport
}

// DownloadSpec 是解析后的可下载地址。
type DownloadSpec struct {
	URL  string
	Mode string // http | hls | ytdlp；空值按 http 处理
	// Engine 是实际执行下载的引擎：native（默认）| ytdlp。
	// 为空时由 Mode 推导；ytdlp 引擎使用 PageURL 重新解析，不依赖会过期的直链。
	Engine string
	// Quality 是 yt-dlp 画质上限（best/2160/1440/1080/720/480），空表示跟随设置。
	Quality string
	// Subtitles 是 yt-dlp 要下载的字幕语言；空表示关闭。
	Subtitles []string
	// PageURL 是页面地址，yt-dlp 引擎用它重新解析。
	PageURL string
	Headers map[string]string
	// RefreshOn410 为 true 时，下载器遇到 410 应先重新解析一次源地址再重试。
	RefreshOn410 bool
	// UseAuth 为 true 时，下载器应带上该源保存的登录凭据（Cookie）。
	UseAuth bool
	// Candidates 是解析地址失败时的有序回退地址（可选，原生 HTTP/HLS 使用）。
	Candidates []string
}

// Source 是所有源都必须实现的接口。
type Source interface {
	ID() string
	Capabilities() []string
	// Scrape 流式产出规范化记录；emit 返回错误时应尽快停止。
	Scrape(ctx context.Context, req ScrapeRequest, emit func(model.Row) error) error
	HealthCheck(ctx context.Context) error
}

// Detailer 是可选能力：按原生 id 抓详情。
type Detailer interface {
	Detail(ctx context.Context, id string) (model.Row, error)
}

// Coverer 是可选能力：解析封面地址。
type Coverer interface {
	Cover(ctx context.Context, r model.Row) (string, error)
}

// DownloadResolver 是可选能力：解析/刷新可下载地址。
// 签名刷新、码率回退等站点细节都封在源内部，下载器不需要认识源名。
type DownloadResolver interface {
	Resolve(ctx context.Context, r model.Row) (DownloadSpec, error)
}

// Refresher 是可选能力：签名地址过期后重新解析这条记录。
type Refresher interface {
	Refresh(ctx context.Context, r model.Row) (model.Row, error)
}

// URLScraper 是可选能力：从一个页面/直链直接生成一条记录（链接抓取）。
type URLScraper interface {
	ScrapeURL(ctx context.Context, rawURL string) (model.Row, error)
}

// PlaylistScraper 是可选能力：从播放清单页批量抓取条目，并返回清单名。
type PlaylistScraper interface {
	ScrapePlaylist(ctx context.Context, rawURL string) (rows []model.Row, name string, err error)
}

// PlaylistSupporter 由「声明式实现」提供：只有解析器真的写了 playlist 段才算支持，
// 否则走普通的单条链接抓取。
type PlaylistSupporter interface {
	SupportsPlaylist() bool
}

// PostFetcher 是可选能力：对第三方解析接口发 POST，返回响应体。
type PostFetcher interface {
	Post(ctx context.Context, rawURL string, headers map[string]string, body string) ([]byte, error)
}

// Registry 保存构造函数、动态导入的源和已启用的清单。
type Registry struct {
	mu        sync.RWMutex
	ctors     map[string]func() Source
	dynamic   map[string]Source
	listCtors map[string]func() ListSource
	listDyn   map[string]ListSource
	manifests []Manifest
	extra     []Manifest
	// aliases 把旧源 id 指到合并后的新源（只影响 Get/Manifest，不新增 UI 条目）。
	aliases map[string]string
}

// manifestFile 是 sources.json 的原始形状；Manifest 里 Output 字段标了 "-"，
// 所以必须经这个中间结构解析，否则 enabled/order/file 永远是零值。
type manifestFile struct {
	Key           string   `json:"key"`
	Name          string   `json:"name"`
	File          string   `json:"file"`
	Enabled       *bool    `json:"enabled"`
	Order         int      `json:"order"`
	Capabilities  []string `json:"capabilities"`
	SiteURL       string   `json:"siteUrl"`
	PageSize      int      `json:"pageSize"`
	SupportsPages *bool    `json:"supportsPages"`
	Incremental   *bool    `json:"incremental"`
	Ranks         []Rank   `json:"ranks"`
	Provider      string   `json:"provider"`
	Tier          string   `json:"tier"`
	Replacement   string   `json:"replacement"`
	Deprecated    bool     `json:"deprecated"`
	ListURL       string   `json:"listUrl"`
	ListLimit     int      `json:"listLimit"`
}

// NewRegistry 从 sources.json 加载清单。
func NewRegistry(configPath string) (*Registry, error) {
	b, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("读取源清单 %s: %w", configPath, err)
	}
	var raw []manifestFile
	if err := jsonx.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("解析源清单: %w", err)
	}
	out := make([]Manifest, 0, len(raw))
	for _, m := range raw {
		key := strings.ToLower(strings.TrimSpace(m.Key))
		if key == "" {
			continue
		}
		name := m.Name
		if name == "" {
			name = key
		}
		enabled := true
		if m.Enabled != nil {
			enabled = *m.Enabled
		}
		supportsPages := true
		if m.SupportsPages != nil {
			supportsPages = *m.SupportsPages
		}
		incremental := true
		if m.Incremental != nil {
			incremental = *m.Incremental
		}
		order := m.Order
		if order == 0 {
			order = 100
		}
		ranks := m.Ranks
		if ranks == nil {
			ranks = []Rank{}
		}
		caps := m.Capabilities
		if caps == nil {
			caps = []string{}
		}
		out = append(out, Manifest{
			Key:           key,
			Name:          name,
			File:          m.File,
			Enabled:       enabled,
			Order:         order,
			Origin:        "builtin",
			Capabilities:  caps,
			SiteURL:       m.SiteURL,
			PageSize:      m.PageSize,
			SupportsPages: supportsPages,
			Incremental:   incremental,
			Ranks:         ranks,
			Provider:      m.Provider,
			Tier:          m.Tier,
			Replacement:   m.Replacement,
			Deprecated:    m.Deprecated,
			ListURL:       m.ListURL,
			ListLimit:     m.ListLimit,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Key < out[j].Key
	})
	return &Registry{
		ctors: map[string]func() Source{}, dynamic: map[string]Source{},
		listCtors: map[string]func() ListSource{}, listDyn: map[string]ListSource{},
		aliases:   map[string]string{},
		manifests: out,
	}, nil
}

// EmptyRegistry 在 sources.json 缺失时使用：前端仍能浏览台账，只是不能抓取。
func EmptyRegistry() *Registry {
	return &Registry{
		ctors: map[string]func() Source{}, dynamic: map[string]Source{},
		listCtors: map[string]func() ListSource{}, listDyn: map[string]ListSource{},
		aliases: map[string]string{},
	}
}

// Register 注册一个源的构造函数（在各适配器的 init 里调用）。
func (r *Registry) Register(id string, ctor func() Source) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ctors[strings.ToLower(id)] = ctor
}

// RegisterList 注册一个 v2 列表源构造函数。
func (r *Registry) RegisterList(id string, ctor func() ListSource) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listCtors == nil {
		r.listCtors = map[string]func() ListSource{}
	}
	r.listCtors[strings.ToLower(id)] = ctor
}

// AddList 挂载一个运行时列表源。
func (r *Registry) AddList(id string, ls ListSource) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listDyn == nil {
		r.listDyn = map[string]ListSource{}
	}
	r.listDyn[strings.ToLower(id)] = ls
}

// RemoveList 移除运行时列表源（禁用/删除源时使用）。
func (r *Registry) RemoveList(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.listDyn, strings.ToLower(id))
}

// GetList 按 id 取列表源；没有 v2 实现时，把已启用的通用源包装成 LegacyList。
func (r *Registry) GetList(id string) (ListSource, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := strings.ToLower(id)
	if ctor, ok := r.listCtors[key]; ok {
		return ctor(), true
	}
	if ls, ok := r.listDyn[key]; ok {
		return ls, true
	}
	// 旧源兼容：有 ranks + scrape 能力的 manifest 可以当列表源使用。
	all := append(append([]Manifest{}, r.manifests...), r.extra...)
	for _, m := range all {
		if m.Key != key || !m.Enabled || !contains(m.Capabilities, "scrape") || len(m.Ranks) == 0 {
			continue
		}
		var src Source
		if ctor, ok := r.ctors[key]; ok {
			src = ctor()
		} else if s, ok := r.dynamic[key]; ok {
			src = s
		}
		if src == nil {
			return nil, false
		}
		provider := m.Provider
		if provider == "" {
			provider = m.Key
		}
		tier := m.Tier
		if tier == "" {
			tier = "legacy"
		}
		return &LegacyList{
			Src: src, Key: m.Key, Name: m.Name, ProviderID: provider,
			Tier: tier, Replacement: m.Replacement, Deprecated: m.Deprecated, Ranks: m.Ranks,
		}, true
	}
	return nil, false
}

// ListSources 返回所有可作为榜单/列表使用的已启用源。
// 配置清单里的通用源和运行时挂载的内置解析器走同一套判定。
func (r *Registry) ListSources() []ListSourceInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ListSourceInfo, 0, len(r.manifests)+len(r.extra)+len(r.listCtors)+len(r.listDyn))
	seen := make(map[string]bool, len(r.manifests)+len(r.extra))

	// 运行时挂载的解析器覆盖同名配置清单，和 Enabled() 的合并规则保持一致。
	imported := make(map[string]Manifest, len(r.extra))
	for _, m := range r.extra {
		imported[m.Key] = m
	}
	all := make([]Manifest, 0, len(r.manifests)+len(r.extra))
	for _, m := range r.manifests {
		if _, ok := imported[m.Key]; ok {
			continue
		}
		all = append(all, m)
	}
	all = append(all, r.extra...)

	for _, m := range all {
		if !m.Enabled || m.Deprecated || !contains(m.Capabilities, "scrape") ||
			(len(m.Ranks) == 0 && m.ListURL == "") {
			continue
		}
		provider := m.Provider
		if provider == "" {
			provider = m.Key
		}
		tier := m.Tier
		if tier == "" {
			if m.Origin == "imported" {
				tier = "imported"
			} else if m.Origin == "builtin" {
				tier = "builtin"
			} else {
				tier = "legacy"
			}
		}
		origin := m.Origin
		if origin == "" {
			origin = "builtin"
		}
		if _, ok := r.listDyn[m.Key]; ok {
			if m.Origin == "imported" {
				origin = "imported"
				if tier == "legacy" {
					tier = "imported"
				}
			} else {
				origin = "builtin"
				tier = "builtin"
			}
		}
		seen[m.Key] = true
		out = append(out, ListSourceInfo{
			Key: m.Key, Name: m.Name, Provider: provider, Tier: tier, Origin: origin,
			Replacement: m.Replacement, Deprecated: m.Deprecated,
			Capabilities: append([]string{}, m.Capabilities...), Ranks: m.Ranks, ListURL: m.ListURL,
		})
	}
	for key, ctor := range r.listCtors {
		if seen[key] {
			continue
		}
		ls := ctor()
		if ls == nil {
			continue
		}
		seen[key] = true
		out = append(out, ListSourceInfo{
			Key: key, Name: key, Provider: ls.Provider(), Tier: "builtin", Origin: "builtin",
			Capabilities: append([]string{}, ls.Capabilities()...),
		})
	}
	for key, ls := range r.listDyn {
		if seen[key] {
			continue
		}
		info := ListSourceInfo{
			Key: key, Name: key, Provider: ls.Provider(), Tier: "builtin", Origin: "imported",
			Capabilities: append([]string{}, ls.Capabilities()...),
		}
		if m, ok := imported[key]; ok {
			info.Name = m.Name
			info.Provider = m.Provider
			info.Ranks = m.Ranks
			info.Replacement = m.Replacement
			info.Deprecated = m.Deprecated
			if m.Origin == "builtin" {
				info.Origin = "builtin"
				info.Tier = "builtin"
			} else if m.Tier != "" {
				info.Tier = m.Tier
			}
			if info.Provider == "" {
				info.Provider = m.Key
			}
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// Add 挂载一个运行时解析器（内置解析器）。同一 id 会覆盖。
func (r *Registry) Add(m Manifest, src Source) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dynamic == nil {
		r.dynamic = map[string]Source{}
	}
	key := strings.ToLower(m.Key)
	r.dynamic[key] = src
	kept := r.extra[:0]
	for _, x := range r.extra {
		if x.Key != key {
			kept = append(kept, x)
		}
	}
	r.extra = append(kept, m)
}

// Remove 卸载一个动态源。
func (r *Registry) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := strings.ToLower(id)
	delete(r.dynamic, key)
	kept := r.extra[:0]
	for _, x := range r.extra {
		if x.Key != key {
			kept = append(kept, x)
		}
	}
	r.extra = kept
}

// sourceRank 固定本地在最前、其他在最后。
func sourceRank(key string) int {
	switch strings.ToLower(key) {
	case "local":
		return 0
	case "other":
		return 2
	default:
		return 1
	}
}

// Enabled 返回已启用的源（通用源 + 内置解析器，按 order 排序）。
// AllManifests 返回包含禁用项的清单，供链接匹配判断“站点已知但源已停用”。
func (r *Registry) AllManifests() []Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Manifest, 0, len(r.manifests)+len(r.extra))
	out = append(out, r.manifests...)
	out = append(out, r.extra...)
	return out
}

func (r *Registry) Enabled() []Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	all := make([]Manifest, 0, len(r.manifests)+len(r.extra))
	for _, m := range r.manifests {
		if !m.Enabled || m.Deprecated {
			continue
		}
		if _, imported := r.dynamic[m.Key]; imported {
			continue
		}
		all = append(all, m)
	}
	for _, m := range r.extra {
		if !m.Deprecated {
			all = append(all, m)
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		ri, rj := sourceRank(all[i].Key), sourceRank(all[j].Key)
		if ri != rj {
			return ri < rj
		}
		if all[i].Order != all[j].Order {
			return all[i].Order < all[j].Order
		}
		return all[i].Key < all[j].Key
	})
	return all
}

// RegisterAlias 把旧源 id 指到合并后的新源；只影响查找，不影响 UI 列表。
func (r *Registry) RegisterAlias(alias, target string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	alias = strings.ToLower(strings.TrimSpace(alias))
	target = strings.ToLower(strings.TrimSpace(target))
	if alias == "" || target == "" || alias == target {
		return
	}
	if r.aliases == nil {
		r.aliases = map[string]string{}
	}
	r.aliases[alias] = target
}

// Aliases 返回旧源 id → 新源 id 的副本；调用方可以安全修改返回值。
func (r *Registry) Aliases() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]string, len(r.aliases))
	for k, v := range r.aliases {
		out[k] = v
	}
	return out
}

// Get 按 id 取适配器（先构造函数，再运行时挂载，最后旧 id 别名）。
func (r *Registry) Get(id string) (Source, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.get(strings.ToLower(id), 0)
}

func (r *Registry) get(key string, depth int) (Source, bool) {
	if ctor, ok := r.ctors[key]; ok {
		return ctor(), true
	}
	if src, ok := r.dynamic[key]; ok {
		return src, true
	}
	if depth < 4 {
		if target, ok := r.aliases[key]; ok {
			return r.get(target, depth+1)
		}
	}
	return nil, false
}

// Manifest 按 id 取清单项（运行时挂载优先，其次配置清单，最后旧 id 别名）。
func (r *Registry) Manifest(id string) (Manifest, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.manifest(strings.ToLower(id), 0)
}

func (r *Registry) manifest(key string, depth int) (Manifest, bool) {
	for _, m := range r.extra {
		if m.Key == key {
			return m, true
		}
	}
	for _, m := range r.manifests {
		if m.Key == key {
			return m, true
		}
	}
	if depth < 4 {
		if target, ok := r.aliases[key]; ok {
			return r.manifest(target, depth+1)
		}
	}
	return Manifest{}, false
}

// DefaultConfigPath 在程序目录/当前目录下找 configs/sources.json。
func DefaultConfigPath() string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, "configs", "sources.json")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join("configs", "sources.json")
}
