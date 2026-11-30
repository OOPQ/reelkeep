package source

import (
	"context"
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

// ListRequest 是榜单/列表抓取的请求；只描述“要哪些位置”，不描述详情。
type ListRequest struct {
	Rank     string
	Pages    []int
	Limit    int
	Skip     int
	PageSize int
	Progress func(phase string, done, total int)
}

// ItemRef 是列表源能提供的最小条目引用。详情/封面/下载由 Provider 引擎补全。
type ItemRef struct {
	Provider  string `json:"provider"`
	NativeID  string `json:"nativeId"`
	PageURL   string `json:"pageUrl"`
	TitleHint string `json:"titleHint,omitempty"`
	CoverURL  string `json:"coverUrl,omitempty"`
	Rank      string `json:"rank,omitempty"`
	Page      int    `json:"page,omitempty"`
}

// ListSource 是 v2 的列表源：只负责“有哪些条目”，不负责详情/下载。
type ListSource interface {
	ID() string
	Provider() string
	Capabilities() []string
	List(ctx context.Context, req ListRequest) ([]ItemRef, error)
	HealthCheck(ctx context.Context) error
}

// ListSourceInfo 是给 UI/API 的列表源摘要。
type ListSourceInfo struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Provider     string   `json:"provider"`
	Tier         string   `json:"tier"`
	Origin       string   `json:"origin,omitempty"`
	Replacement  string   `json:"replacement,omitempty"`
	Deprecated   bool     `json:"deprecated,omitempty"`
	Capabilities []string `json:"capabilities"`
	Ranks        []Rank   `json:"ranks,omitempty"`
	ListURL      string   `json:"listUrl,omitempty"`
}

// LegacyList 把旧 source.Source 适配成 ListSource。
// 旧源仍按原逻辑抓列表，但只保留 provider/nativeID/pageURL 这三样，
// 后续可以逐步把 detail/download 从旧源里拿掉。
type LegacyList struct {
	Src         Source
	Key         string
	Name        string
	ProviderID  string
	Tier        string
	Replacement string
	Deprecated  bool
	Ranks       []Rank
}

// ID 返回源 key。
func (l *LegacyList) ID() string { return l.Key }

// Provider 返回该列表源产出的 provider。
func (l *LegacyList) Provider() string {
	if l.ProviderID != "" {
		return l.ProviderID
	}
	return l.Key
}

// Capabilities 返回能力。
func (l *LegacyList) Capabilities() []string { return []string{"list", "legacy"} }

// List 复用旧源的 Scrape，只保留列表引用。
func (l *LegacyList) List(ctx context.Context, req ListRequest) ([]ItemRef, error) {
	var refs []ItemRef
	err := l.Src.Scrape(ctx, ScrapeRequest{
		Rank: req.Rank, Pages: req.Pages, Limit: req.Limit, Skip: req.Skip,
		PageSize: req.PageSize, Progress: req.Progress,
	}, func(r model.Row) error {
		provider := strings.TrimSpace(r.Source)
		if provider == "" {
			provider = l.Provider()
		}
		native := strings.TrimSpace(r.SourceID)
		if native == "" {
			native = strings.TrimSpace(r.Token)
		}
		pageURL := strings.TrimSpace(r.PageURL)
		if pageURL == "" {
			pageURL = strings.TrimSpace(r.URL)
		}
		page, _ := strconv.Atoi(strings.TrimSpace(r.Page))
		refs = append(refs, ItemRef{
			Provider: provider, NativeID: native, PageURL: pageURL,
			TitleHint: r.Title, CoverURL: r.CoverURL, Rank: r.Rank, Page: page,
		})
		return nil
	})
	return refs, err
}

// HealthCheck 复用旧源健康检查。
func (l *LegacyList) HealthCheck(ctx context.Context) error { return l.Src.HealthCheck(ctx) }

// Info 返回列表源摘要。
func (l *LegacyList) Info() ListSourceInfo {
	tier := l.Tier
	if tier == "" {
		tier = "legacy"
	}
	return ListSourceInfo{
		Key: l.Key, Name: l.Name, Provider: l.Provider(), Tier: tier,
		Replacement: l.Replacement, Deprecated: l.Deprecated,
		Capabilities: l.Capabilities(), Ranks: l.Ranks,
	}
}
