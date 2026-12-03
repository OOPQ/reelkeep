package api

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/store"
)

// rowQueryFromRequest 解析媒体库的筛选参数（/api/rows 与 /api/rows/tokens 共用）。
func (s *Server) rowQueryFromRequest(r *http.Request) store.RowQuery {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	if offset < 0 {
		offset = 0
	}
	minDur, _ := strconv.Atoi(q.Get("minDur"))
	var tags []int64
	for _, raw := range strings.Split(q.Get("tags"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && id > 0 {
			tags = append(tags, id)
		}
	}
	src := strings.TrimSpace(q.Get("source"))
	return store.RowQuery{
		Q:          strings.TrimSpace(q.Get("q")),
		Status:     q.Get("status"),
		Source:     src,
		SourceKeys: s.expandSourceKeys(src),
		Flag:       q.Get("flag"),
		Res:        q.Get("res"),
		MinDur:     minDur,
		Tags:       tags,
		Sort:       q.Get("sort"),
		Dir:        q.Get("dir"),
		Offset:     offset,
		Limit:      limit,
	}
}

// expandSourceKeys 把来源筛选归一化成可与 items.source 比较的小写 key 集合：
//   - 空/all → 不过滤；
//   - unknown → 空来源（历史数据可能有空 source）；
//   - 其他 → 先沿别名链归一，再带上所有指向链上节点的别名，避免合并源漏数据。
func (s *Server) expandSourceKeys(raw string) []string {
	key := strings.ToLower(strings.TrimSpace(raw))
	if key == "" || key == "all" {
		return nil
	}
	if key == "unknown" {
		return []string{""}
	}
	aliases := map[string]string{}
	if s.reg != nil {
		aliases = s.reg.Aliases()
	}
	chain := []string{key}
	seen := map[string]bool{key: true}
	cur := key
	for i := 0; i < 8; i++ {
		next := strings.ToLower(strings.TrimSpace(aliases[cur]))
		if next == "" || seen[next] {
			break
		}
		chain = append(chain, next)
		seen[next] = true
		cur = next
	}
	chainSet := make(map[string]bool, len(chain))
	for _, k := range chain {
		chainSet[k] = true
	}
	for alias, target := range aliases {
		alias = strings.ToLower(strings.TrimSpace(alias))
		target = strings.ToLower(strings.TrimSpace(target))
		if alias != "" && chainSet[target] && !chainSet[alias] {
			chain = append(chain, alias)
			chainSet[alias] = true
		}
	}
	sort.Strings(chain)
	out := make([]string, 0, len(chain))
	for _, k := range chain {
		if len(out) == 0 || out[len(out)-1] != k {
			out = append(out, k)
		}
	}
	return out
}

// handleRows 是媒体库的服务端分页/筛选接口。
func (s *Server) handleRows(w http.ResponseWriter, r *http.Request) {
	q := s.rowQueryFromRequest(r)
	rows, total, err := s.st.QueryRows(q)
	if err != nil {
		bad(w, "查询失败: "+err.Error())
		return
	}
	rows = s.attachTags(rows)
	s.populateRowCovers(rows)
	s.populateRowPreviews(rows)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "rows": rows, "total": total, "offset": q.Offset, "limit": q.Limit,
	})
}

// handleRowTokens 只返回筛选后的 token 列表（按当前排序），给预览翻页用。
func (s *Server) handleRowTokens(w http.ResponseWriter, r *http.Request) {
	q := s.rowQueryFromRequest(r)
	tokens, err := s.st.QueryTokens(q)
	if err != nil {
		bad(w, "查询失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tokens": tokens, "total": len(tokens)})
}
