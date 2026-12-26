package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

// chartEntryFilter 是榜单条目列表的筛选条件；所有条件服务端生效，
// facets 与列表共用同一套判断，避免数字和结果不一致。
type chartEntryFilter struct {
	Status      string
	Query       string
	RankFrom    int
	RankTo      int
	MinScore    float64
	MaxScore    float64
	HasMinScore bool
	HasMaxScore bool
}

// chartEntryFacets 是状态胶囊的计数。
//   - Total   当前快照总条数
//   - Matched 应用关键词/排名/热度后（含 ignored）
//   - Visible Matched - ignored，对应「全部」
//   - Counts  各状态条数，合计等于 Matched
type chartEntryFacets struct {
	Total   int            `json:"total"`
	Matched int            `json:"matched"`
	Visible int            `json:"visible"`
	Counts  map[string]int `json:"counts"`
}

func parseChartEntryFilter(r *http.Request) chartEntryFilter {
	q := r.URL.Query()
	f := chartEntryFilter{
		Status: strings.TrimSpace(q.Get("status")),
		Query:  strings.TrimSpace(q.Get("q")),
	}
	if f.Status == "all" {
		f.Status = ""
	}
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("rankFrom"))); err == nil && v > 0 {
		f.RankFrom = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(q.Get("rankTo"))); err == nil && v > 0 {
		f.RankTo = v
	}
	if f.RankFrom > 0 && f.RankTo > 0 && f.RankFrom > f.RankTo {
		f.RankFrom, f.RankTo = f.RankTo, f.RankFrom
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(q.Get("minScore")), 64); err == nil && v > 0 {
		f.MinScore = v
		f.HasMinScore = true
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(q.Get("maxScore")), 64); err == nil && v > 0 {
		f.MaxScore = v
		f.HasMaxScore = true
	}
	if f.HasMinScore && f.HasMaxScore && f.MinScore > f.MaxScore {
		f.MinScore, f.MaxScore = f.MaxScore, f.MinScore
	}
	return f
}

// matchesNonStatus 只判断关键词/排名/热度；状态在 facets 之后处理。
func (f chartEntryFilter) matchesNonStatus(entry model.RankEntry) bool {
	if f.RankFrom > 0 && entry.Rank < f.RankFrom {
		return false
	}
	if f.RankTo > 0 && entry.Rank > f.RankTo {
		return false
	}
	if f.HasMinScore && entry.Score < f.MinScore {
		return false
	}
	if f.HasMaxScore && entry.Score > f.MaxScore {
		return false
	}
	if f.Query == "" {
		return true
	}
	needle := strings.ToLower(f.Query)
	hay := strings.ToLower(entry.Title + "\x00" + entry.Token + "\x00" + entry.PageURL)
	return strings.Contains(hay, needle)
}

func chartEntryStatus(entry model.RankEntry, statuses map[string]string) string {
	if status := statuses[entry.Token]; status != "" {
		return status
	}
	return "new"
}

// chartEntryFacetsFor 先做非状态筛选，再按状态计数；状态本身不参与。
func chartEntryFacetsFor(entries []model.RankEntry, statuses map[string]string, filter chartEntryFilter) chartEntryFacets {
	facets := chartEntryFacets{Total: len(entries), Counts: map[string]int{}}
	for _, entry := range entries {
		if !filter.matchesNonStatus(entry) {
			continue
		}
		facets.Matched++
		facets.Counts[chartEntryStatus(entry, statuses)]++
	}
	facets.Visible = facets.Matched - facets.Counts["ignored"]
	if facets.Visible < 0 {
		facets.Visible = 0
	}
	return facets
}

// filterChartEntries 返回列表结果：未指定状态时默认隐藏已忽略，
// 指定状态时严格按该状态筛选。
func filterChartEntries(entries []model.RankEntry, statuses map[string]string, filter chartEntryFilter) []model.RankEntry {
	out := make([]model.RankEntry, 0, len(entries))
	for _, entry := range entries {
		if !filter.matchesNonStatus(entry) {
			continue
		}
		status := chartEntryStatus(entry, statuses)
		if filter.Status == "" {
			if status == "ignored" {
				continue
			}
		} else if status != filter.Status {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// statusesForTokenList 只返回给定条目的状态，避免把整份状态表塞进响应。
func statusesForTokenList(entries []model.RankEntry, statuses map[string]string) map[string]string {
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		if status := statuses[entry.Token]; status != "" {
			out[entry.Token] = status
		}
	}
	return out
}
