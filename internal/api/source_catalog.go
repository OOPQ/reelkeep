package api

import (
	"sort"
	"strings"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/source"
)

// sourceCatalogItem 是来源选择器使用的统一目录项。
// 它只描述“来源是什么”，不包含台账计数；计数由前端根据 /api/state.rows 计算。
type sourceCatalogItem struct {
	Key          string        `json:"key"`
	Label        string        `json:"label"`
	Kind         string        `json:"kind"` // builtin | provider | internal
	Enabled      bool          `json:"enabled"`
	Capabilities []string      `json:"capabilities,omitempty"`
	Ranks        []source.Rank `json:"ranks,omitempty"`
	Aliases      []string      `json:"aliases,omitempty"`
}

// sourceCatalog 汇总内置解析器、配置源、Provider 标签和旧源别名。
// 每次 /api/state 都会调用；这里只做内存合并，不读凭据、不查数据库。
func (s *Server) sourceCatalog() []sourceCatalogItem {
	items := make(map[string]*sourceCatalogItem, 32)
	order := make([]string, 0, 32)

	add := func(key, label, kind string, enabled bool, caps []string, ranks []source.Rank) {
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" {
			return
		}
		it, ok := items[key]
		if !ok {
			it = &sourceCatalogItem{
				Key: key, Label: strings.TrimSpace(label), Kind: kind, Enabled: enabled,
			}
			items[key] = it
			order = append(order, key)
		} else {
			if it.Label == "" {
				it.Label = strings.TrimSpace(label)
			}
			if kind == "builtin" {
				it.Kind = kind
				it.Enabled = enabled
			}
		}
		if len(caps) > 0 {
			it.Capabilities = append([]string{}, caps...)
		}
		if len(ranks) > 0 {
			it.Ranks = append([]source.Rank{}, ranks...)
		}
	}

	if s.srcMgr != nil {
		for _, it := range s.srcMgr.Catalog() {
			add(it.ID, it.Name, "builtin", it.Enabled, it.Capabilities, it.Ranks)
		}
	}
	if s.reg != nil {
		for _, m := range s.reg.Enabled() {
			add(m.Key, m.Name, "builtin", true, m.Capabilities, m.Ranks)
		}
	}
	for key, label := range identity.Labels {
		add(key, label, sourceKind(key), true, nil, nil)
	}
	// 配置源可能先以 builtin 出现，但 web/local/other 等属于内部来源类别。
	for key, it := range items {
		it.Kind = sourceKind(key)
	}

	if s.reg != nil {
		for alias, target := range s.reg.Aliases() {
			alias = strings.ToLower(strings.TrimSpace(alias))
			target = strings.ToLower(strings.TrimSpace(target))
			if alias == "" || target == "" || alias == target {
				continue
			}
			it, ok := items[target]
			if !ok {
				add(target, identity.Label(target), sourceKind(target), true, nil, nil)
				it = items[target]
			}
			// 别名不单独成为选项。
			delete(items, alias)
			it.Aliases = append(it.Aliases, alias)
		}
	}

	sort.Strings(order)
	out := make([]sourceCatalogItem, 0, len(order))
	for _, key := range order {
		it, ok := items[key]
		if !ok {
			continue
		}
		sort.Strings(it.Aliases)
		out = append(out, *it)
	}
	return out
}

// sourceKind 把已知来源归类：内部固定标签 / yt-dlp provider / 内置解析器。
func sourceKind(key string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "local", "web", "other", "torrent", "magnet":
		return "internal"
	}
	if identity.IsProvider(key) {
		return "provider"
	}
	return "builtin"
}
