package rank

import (
	"context"
	"fmt"
	"strings"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// ListSourceFetcher 用现有 ListSource 抓取榜单列表（原生源和规则源共用）。
type ListSourceFetcher struct {
	Reg interface {
		GetList(string) (source.ListSource, bool)
	}
}

func (f *ListSourceFetcher) Fetch(ctx context.Context, chart model.RankChart, req Request) ([]model.RankEntry, error) {
	if f.Reg == nil {
		return nil, fmt.Errorf("列表源注册表不可用")
	}
	sourceID := strings.TrimSpace(chart.SourceID)
	if sourceID == "" {
		return nil, fmt.Errorf("榜单缺少 source_id: %s", chart.ID)
	}
	ls, ok := f.Reg.GetList(sourceID)
	if !ok {
		return nil, fmt.Errorf("源未启用或未注册: %s", sourceID)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	refs, err := ls.List(ctx, source.ListRequest{
		Rank: chart.ChartKey, Limit: limit, PageSize: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]model.RankEntry, 0, len(refs))
	for i, ref := range refs {
		provider := strings.TrimSpace(ref.Provider)
		if provider == "" {
			provider = sourceID
		}
		native := strings.TrimSpace(ref.NativeID)
		if native == "" {
			continue
		}
		entry := ref.RankEntry(i + 1)
		entry.Token = identity.Token(provider, native)
		entry.UID = identity.UID(provider, native)
		out = append(out, entry)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("列表源没有返回条目: %s", chart.ID)
	}
	return out, nil
}
