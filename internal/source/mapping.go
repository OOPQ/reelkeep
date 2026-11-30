package source

import "github.com/OOPQ/reelkeep/internal/model"

// RankEntry 把列表源引用转成榜单条目；token/uid 由 rank 层按 provider 规则生成。
func (r ItemRef) RankEntry(rank int) model.RankEntry {
	return model.RankEntry{
		Rank:     rank,
		Title:    r.TitleHint,
		PageURL:  r.PageURL,
		CoverURL: r.CoverURL,
	}
}
