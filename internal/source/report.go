package source

import (
	"sort"
	"sync"

	"github.com/OOPQ/reelkeep/internal/model"
)

// ScrapeReport 收集一轮抓取的现场信息：翻了几页、哪些字段没取到。
// 只用于诊断，不参与业务判断；并发安全。
type ScrapeReport struct {
	mu         sync.Mutex
	pages      int
	listRows   int
	detailRows int
	empty      map[string]int
}

func (r *ScrapeReport) ensure() {
	if r.empty == nil {
		r.empty = map[string]int{}
	}
}

// AddPage 记录列表页解析出的条目数。
func (r *ScrapeReport) AddPage(rows int) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.pages++
	r.listRows += rows
	r.mu.Unlock()
}

// ObserveList 记录列表字段的空值情况。
func (r *ScrapeReport) ObserveList(row model.Row) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.ensure()
	observeRow(r.empty, "list", row)
	r.mu.Unlock()
}

// ObserveDetail 记录详情字段的空值情况。
func (r *ScrapeReport) ObserveDetail(row model.Row) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.ensure()
	r.detailRows++
	observeRow(r.empty, "detail", row)
	r.mu.Unlock()
}

// Snapshot 返回可序列化的诊断快照。
func (r *ScrapeReport) Snapshot() map[string]any {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]any, len(r.empty)+4)
	out["pages"] = r.pages
	out["listRows"] = r.listRows
	out["detailRows"] = r.detailRows
	empty := make(map[string]int, len(r.empty))
	for k, v := range r.empty {
		empty[k] = v
	}
	out["emptyFields"] = empty
	return out
}

// EmptyFields 返回按出现次数排序的字段名，便于日志一行展示。
func (r *ScrapeReport) EmptyFields() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	type item struct {
		name string
		n    int
	}
	list := make([]item, 0, len(r.empty))
	for k, n := range r.empty {
		list = append(list, item{k, n})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].n != list[j].n {
			return list[i].n > list[j].n
		}
		return list[i].name < list[j].name
	})
	out := make([]string, len(list))
	for i, it := range list {
		out[i] = it.name
	}
	return out
}

func observeRow(empty map[string]int, kind string, row model.Row) {
	add := func(name, v string) {
		if v == "" {
			empty[kind+"."+name]++
		}
	}
	add("title", row.Title)
	add("url", row.URL)
	add("cover", row.CoverURL)
	add("pageUrl", row.PageURL)
	add("duration", row.Duration)
}
