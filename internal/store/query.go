package store

import (
	"fmt"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

// RowQuery 是服务端分页/筛选参数。
type RowQuery struct {
	Q      string
	Status string
	Source string
	// SourceKeys 是规范化后的来源 key 集合（含合并源别名）；为空时退回 Source 精确匹配。
	SourceKeys []string
	Flag       string
	Res        string
	MinDur     int
	Tags       []int64
	Sort       string
	Dir        string
	Offset     int
	Limit      int
}

func (q RowQuery) where() (string, []any) {
	var parts []string
	var args []any
	parts = append(parts, "status <> 'recycled'")
	if q.Status != "" && q.Status != "all" {
		parts = append(parts, "status = ?")
		args = append(args, q.Status)
	}
	if len(q.SourceKeys) > 0 {
		ph := strings.TrimRight(strings.Repeat("?,", len(q.SourceKeys)), ",")
		parts = append(parts, "LOWER(COALESCE(source,'')) IN ("+ph+")")
		for _, key := range q.SourceKeys {
			args = append(args, strings.ToLower(strings.TrimSpace(key)))
		}
	} else if q.Source != "" && q.Source != "all" {
		parts = append(parts, "LOWER(COALESCE(source,'')) = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(q.Source)))
	}
	if q.Res != "" && q.Res != "all" {
		const w = "CAST(substr(res,1,instr(res,'x')-1) AS INTEGER)"
		const h = "CAST(substr(res,instr(res,'x')+1) AS INTEGER)"
		const short = "(CASE WHEN instr(res,'x')>0 THEN MIN(" + w + "," + h + ") ELSE 0 END)"
		switch q.Res {
		case "1080", "720", "4k":
			threshold := map[string]int{"720": 720, "1080": 1080, "4k": 2160}[q.Res]
			parts = append(parts, short+" >= ?")
			args = append(args, threshold)
		case "portrait":
			parts = append(parts, w+" < "+h)
		default:
			parts = append(parts, "res = ?")
			args = append(args, q.Res)
		}
	}
	if q.MinDur > 0 {
		parts = append(parts, "CAST(NULLIF(seconds,'') AS INTEGER) >= ?")
		args = append(args, q.MinDur)
	}
	if len(q.Tags) > 0 {
		ph := strings.TrimRight(strings.Repeat("?,", len(q.Tags)), ",")
		parts = append(parts, "token IN (SELECT i.token FROM item_tags it JOIN items i ON i.uid = it.item_uid OR i.token = it.token WHERE it.tag_id IN ("+ph+") GROUP BY i.token HAVING COUNT(DISTINCT it.tag_id) = ?)")
		for _, id := range q.Tags {
			args = append(args, id)
		}
		args = append(args, len(q.Tags))
	}
	switch q.Flag {
	case "fav":
		parts = append(parts, "fav = '1'")
	case "have":
		parts = append(parts, "file_name <> ''")
	case "miss":
		parts = append(parts, "file_name = ''")
	case "towatch":
		parts = append(parts, "file_name <> '' AND last_play = ''")
	case "watched":
		parts = append(parts, "last_play <> ''")
	case "rated":
		parts = append(parts, "CAST(NULLIF(rating,'') AS INTEGER) > 0")
	case "top":
		parts = append(parts, "CAST(NULLIF(rating,'') AS INTEGER) >= 4")
	case "today":
		parts = append(parts, "substr(first_seen,1,10) = date('now','localtime')")
	}
	search := strings.TrimSpace(q.Q)
	if search != "" {
		if len([]rune(search)) >= 3 {
			parts = append(parts, "rowid IN (SELECT rowid FROM items_fts WHERE items_fts MATCH ?)")
			args = append(args, ftsQuery(search))
		} else {
			like := "%" + strings.ToLower(search) + "%"
			parts = append(parts, "(LOWER(title) LIKE ? OR LOWER(token) LIKE ? OR LOWER(source) LIKE ? OR LOWER(note) LIKE ?)")
			args = append(args, like, like, like, like)
		}
	}
	return strings.Join(parts, " AND "), args
}

func ftsQuery(s string) string {
	fields := strings.Fields(s)
	for i, f := range fields {
		f = strings.ReplaceAll(f, `"`, `""`)
		fields[i] = `"` + f + `"`
	}
	return strings.Join(fields, " ")
}

func (q RowQuery) order() string {
	dir := "ASC"
	if strings.EqualFold(q.Dir, "desc") {
		dir = "DESC"
	}
	switch strings.ToLower(q.Sort) {
	case "title":
		return "LOWER(title) " + dir + ", rowid"
	case "duration":
		return "CAST(NULLIF(seconds,'') AS INTEGER) " + dir + ", rowid"
	case "views":
		return "CAST(NULLIF(views,'') AS INTEGER) " + dir + ", rowid"
	case "likes":
		return "CAST(NULLIF(likes,'') AS INTEGER) " + dir + ", rowid"
	case "rating":
		return "CAST(NULLIF(rating,'') AS INTEGER) " + dir + ", rowid"
	case "first_seen":
		return "first_seen " + dir + ", rowid"
	case "file_size":
		return "CAST(NULLIF(file_size,'') AS INTEGER) " + dir + ", rowid"
	case "file_added_at":
		return "file_added_at " + dir + ", rowid"
	case "rank":
		return "CAST(NULLIF(rank,'') AS INTEGER) " + dir + ", rowid"
	default:
		return "rowid DESC"
	}
}

// QueryTokens 返回筛选后的全部 token（按当前排序），用于预览翻页等只需要 id 的场景。
func (s *Store) QueryTokens(q RowQuery) ([]string, error) {
	const maxTokens = 50000
	where, args := q.where()
	rows, err := s.db.Query("SELECT token FROM items WHERE "+where+" ORDER BY "+q.order()+" LIMIT ?", append(args, maxTokens)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0, 256)
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil && t != "" {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

// QueryRows 返回筛选后的当前页和总数。
// ExistingTokens 返回给定 token 中已经进入媒体库（未在回收站）的集合。
// 榜单状态用它把“已在媒体库”的条目标记为已入库，而不是只看待入库表。
func (s *Store) ExistingTokens(tokens []string) (map[string]bool, error) {
	out := make(map[string]bool, len(tokens))
	unique := make([]string, 0, len(tokens))
	seen := make(map[string]bool, len(tokens))
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" || seen[token] {
			continue
		}
		seen[token] = true
		unique = append(unique, token)
	}
	for start := 0; start < len(unique); start += 400 {
		end := start + 400
		if end > len(unique) {
			end = len(unique)
		}
		chunk := unique[start:end]
		marks := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, token := range chunk {
			marks[i] = "?"
			args[i] = token
		}
		rows, err := s.db.Query("SELECT token FROM items WHERE status <> 'recycled' AND token IN ("+strings.Join(marks, ",")+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var token string
			if err := rows.Scan(&token); err != nil {
				rows.Close()
				return nil, err
			}
			out[token] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

func (s *Store) QueryRows(q RowQuery) ([]model.Row, int, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	where, args := q.where()
	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM items WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sql := fmt.Sprintf("SELECT %s, COALESCE(uid,'') FROM items WHERE %s ORDER BY %s LIMIT ? OFFSET ?", s.cols, where, q.order())
	args = append(args, limit, offset)
	rows, err := s.db.Query(sql, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []model.Row
	for rows.Next() {
		var r model.Row
		dest := append(r.Ptrs(), &r.UID)
		if err := rows.Scan(dest...); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}
