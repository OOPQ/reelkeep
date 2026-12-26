package store

import (
	"database/sql"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

const inboxSelect = `SELECT id,dedupe_key,kind,batch_id,batch_name,url,source,source_id,engine,origin,
	chart_id,chart_key,rank,title,page_url,media_url,cover_url,duration,seconds,token,uid,size,
	content_type,mode,online,range_ok,probe_error,error,row_json,status,created_at,updated_at
	FROM inbox_items`

type InboxFilter struct {
	Status  string
	Kind    string
	Source  string
	ChartID string
	Query   string
	Offset  int
	Limit   int
}

func InboxKey(it model.InboxItem) string {
	if strings.TrimSpace(it.Token) != "" {
		return "t:" + strings.ToLower(strings.TrimSpace(it.Token))
	}
	u := strings.TrimSpace(it.PageURL)
	if u == "" {
		u = strings.TrimSpace(it.URL)
	}
	if u != "" {
		return "u:" + strings.ToLower(u)
	}
	if it.Source != "" || it.SourceID != "" {
		return "s:" + strings.ToLower(it.Source) + ":" + strings.ToLower(it.SourceID)
	}
	return ""
}

func (s *Store) migrateLinkCandidates() error {
	ok, err := s.hasTable(s.db, "link_candidates")
	if err != nil || !ok {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT OR IGNORE INTO inbox_items
		(dedupe_key,kind,batch_id,url,source,title,page_url,media_url,token,uid,size,
		 content_type,mode,online,range_ok,probe_error,error,status,created_at,updated_at)
		SELECT 'u:'||lower(trim(url)),'link',batch_id,url,source,title,page_url,media_url,token,uid,size,
		 content_type,mode,online,range_ok,probe_error,error,status,created_at,updated_at
		FROM link_candidates`)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DROP TABLE link_candidates`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) hasTable(q queryer, name string) (bool, error) {
	var n int
	err := q.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&n)
	return n > 0, err
}

func (s *Store) UpsertInboxItems(items []model.InboxItem) ([]model.InboxItem, error) {
	now := time.Now().Format("2006-01-02 15:04:05")
	out := make([]model.InboxItem, 0, len(items))
	for _, it := range items {
		it.URL = strings.TrimSpace(it.URL)
		it.PageURL = strings.TrimSpace(it.PageURL)
		if it.PageURL == "" {
			it.PageURL = it.URL
		}
		if it.URL == "" {
			it.URL = it.PageURL
		}
		if it.URL == "" && it.PageURL == "" && it.Token == "" {
			continue
		}
		if it.Kind == "" {
			it.Kind = "link"
		}
		if it.Status == "" {
			it.Status = "pending"
		}
		if it.CreatedAt == "" {
			it.CreatedAt = now
		}
		it.UpdatedAt = now
		it.DedupeKey = InboxKey(it)
		// 链接候选与抓取行合并：同一 URL 只保留一条待入库。
		if it.Kind != "link" && it.URL != "" {
			var key string
			err := s.db.QueryRow(`SELECT dedupe_key FROM inbox_items
				WHERE (url=? OR page_url=?) AND kind='link' LIMIT 1`, it.URL, it.PageURL).Scan(&key)
			if err == nil {
				it.DedupeKey = key
			}
		}
		it.HasRow = it.RowJSON != ""
		var id int64
		err := s.db.QueryRow(`INSERT INTO inbox_items
			(dedupe_key,kind,batch_id,batch_name,url,source,source_id,engine,origin,chart_id,chart_key,
			 rank,title,page_url,media_url,cover_url,duration,seconds,token,uid,size,content_type,mode,
			 online,range_ok,probe_error,error,row_json,status,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(dedupe_key) DO UPDATE SET
			 kind=excluded.kind, batch_id=excluded.batch_id, batch_name=excluded.batch_name,
			 url=excluded.url, source=excluded.source, source_id=excluded.source_id,
			 engine=excluded.engine, origin=excluded.origin, chart_id=excluded.chart_id,
			 chart_key=excluded.chart_key, rank=excluded.rank, title=excluded.title,
			 page_url=excluded.page_url, media_url=excluded.media_url, cover_url=excluded.cover_url,
			 duration=excluded.duration, seconds=excluded.seconds, token=excluded.token, uid=excluded.uid,
			 size=excluded.size, content_type=excluded.content_type, mode=excluded.mode,
			 online=excluded.online, range_ok=excluded.range_ok, probe_error=excluded.probe_error,
			 error=excluded.error,
			 row_json=CASE WHEN excluded.row_json != '' THEN excluded.row_json ELSE inbox_items.row_json END,
			 status=CASE WHEN inbox_items.status IN ('added','ignored') THEN inbox_items.status
			             WHEN excluded.status='pending' THEN 'pending' ELSE excluded.status END,
			 updated_at=excluded.updated_at
			RETURNING id`,
			it.DedupeKey, it.Kind, it.BatchID, it.BatchName, it.URL, it.Source, it.SourceID,
			it.Engine, it.Origin, it.ChartID, it.ChartKey, it.Rank, it.Title, it.PageURL,
			it.MediaURL, it.CoverURL, it.Duration, it.Seconds, it.Token, it.UID, it.Size,
			it.ContentType, it.Mode, boolInt(it.Online), boolInt(it.Range), it.ProbeError,
			it.Error, it.RowJSON, it.Status, it.CreatedAt, it.UpdatedAt).Scan(&id)
		if err != nil {
			return nil, err
		}
		it.ID = id
		out = append(out, it)
	}
	return out, nil
}

func (s *Store) ListInboxItems(f InboxFilter) ([]model.InboxItem, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if v := strings.TrimSpace(f.Status); v != "" && v != "all" {
		where = append(where, "status=?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.Kind); v != "" && v != "all" {
		where = append(where, "kind=?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.Source); v != "" {
		where = append(where, "source=?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.ChartID); v != "" {
		where = append(where, "chart_id=?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.Query); v != "" {
		where = append(where, "(title LIKE ? OR url LIKE ? OR page_url LIKE ? OR token LIKE ?)")
		q := "%" + v + "%"
		args = append(args, q, q, q, q)
	}
	var total int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM inbox_items WHERE "+strings.Join(where, " AND "), args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	q := inboxSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, err := scanInbox(rows)
	return out, total, err
}

// InboxStatusByChart returns the latest meaningful inbox status for every
// token in a chart, keyed by token, plus counts of the resolved statuses.
func (s *Store) InboxStatusByChart(chartID string) (map[string]string, map[string]int, error) {
	rows, err := s.db.Query(`SELECT token,status FROM inbox_items
		WHERE chart_id=? AND token != '' ORDER BY id`, strings.TrimSpace(chartID))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	statuses := map[string]string{}
	for rows.Next() {
		var token, status string
		if err := rows.Scan(&token, &status); err != nil {
			return nil, nil, err
		}
		statuses[token] = strongerInboxStatus(statuses[token], status)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	counts := map[string]int{}
	for _, status := range statuses {
		counts[status]++
	}
	return statuses, counts, nil
}

// InboxStatusForChartTokens returns the latest meaningful inbox status for the
// given tokens only. Callers pass the current snapshot's tokens so historical
// inbox rows can never leak into chart facet counts.
func (s *Store) InboxStatusForChartTokens(chartID string, tokens []string) (map[string]string, error) {
	statuses := map[string]string{}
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
		args := make([]any, 0, len(chunk)+1)
		args = append(args, strings.TrimSpace(chartID))
		for i, token := range chunk {
			marks[i] = "?"
			args = append(args, token)
		}
		rows, err := s.db.Query(`SELECT token,status FROM inbox_items
			WHERE chart_id=? AND token IN (`+strings.Join(marks, ",")+`) ORDER BY id`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var token, status string
			if err := rows.Scan(&token, &status); err != nil {
				rows.Close()
				return nil, err
			}
			statuses[token] = strongerInboxStatus(statuses[token], status)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return statuses, nil
}

func strongerInboxStatus(a, b string) string {
	rank := func(s string) int {
		switch s {
		case "added":
			return 6
		case "queued":
			return 5
		case "pending":
			return 4
		case "failed":
			return 3
		case "ignored":
			return 2
		default:
			return 1
		}
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}

// InboxChartCounts returns pending/queued/failed inbox counts keyed by chart ID.
func (s *Store) InboxChartCounts() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT chart_id, COUNT(*) FROM inbox_items
		WHERE chart_id != '' AND status IN ('pending','queued','failed')
		GROUP BY chart_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (s *Store) GetInboxItems(ids []int64) ([]model.InboxItem, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	marks := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		marks[i] = "?"
		args[i] = id
	}
	rows, err := s.db.Query(inboxSelect+" WHERE id IN ("+strings.Join(marks, ",")+") ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanInbox(rows)
}

func scanInbox(rows *sql.Rows) ([]model.InboxItem, error) {
	var out []model.InboxItem
	for rows.Next() {
		var it model.InboxItem
		var online, ranges int
		if err := rows.Scan(&it.ID, &it.DedupeKey, &it.Kind, &it.BatchID, &it.BatchName,
			&it.URL, &it.Source, &it.SourceID, &it.Engine, &it.Origin, &it.ChartID, &it.ChartKey,
			&it.Rank, &it.Title, &it.PageURL, &it.MediaURL, &it.CoverURL, &it.Duration, &it.Seconds,
			&it.Token, &it.UID, &it.Size, &it.ContentType, &it.Mode, &online, &ranges,
			&it.ProbeError, &it.Error, &it.RowJSON, &it.Status, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		it.Online, it.Range, it.HasRow = online != 0, ranges != 0, it.RowJSON != ""
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) SetInboxStatus(ids []int64, status string) error {
	if len(ids) == 0 {
		return nil
	}
	marks := make([]string, len(ids))
	args := make([]any, 0, len(ids)+2)
	args = append(args, status, time.Now().Format("2006-01-02 15:04:05"))
	for i, id := range ids {
		marks[i] = "?"
		args = append(args, id)
	}
	_, err := s.db.Exec("UPDATE inbox_items SET status=?, updated_at=? WHERE id IN ("+strings.Join(marks, ",")+")", args...)
	return err
}

func (s *Store) SetInboxStatusByURLs(urls []string, status string) error {
	if len(urls) == 0 {
		return nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if _, err := s.db.Exec(`UPDATE inbox_items SET status=?, updated_at=? WHERE url=? OR page_url=?`, status, now, u, u); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteInboxItems(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	marks := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		marks[i] = "?"
		args[i] = id
	}
	_, err := s.db.Exec("DELETE FROM inbox_items WHERE id IN ("+strings.Join(marks, ",")+")", args...)
	return err
}

func (s *Store) ResetQueuedInboxItems() (int64, error) {
	res, err := s.db.Exec(`UPDATE inbox_items SET status='pending', updated_at=? WHERE status='queued'`,
		time.Now().Format("2006-01-02 15:04:05"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) PruneAddedInboxItems(before string) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM inbox_items WHERE status='added' AND updated_at < ?`, before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) InboxSummary() (map[string]int, error) {
	out := map[string]int{}
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM inbox_items GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// ---- 旧 API 兼容包装 ----

func (s *Store) UpsertLinkCandidates(items []model.LinkCandidate) ([]model.LinkCandidate, error) {
	for i := range items {
		if items[i].Kind == "" {
			items[i].Kind = "link"
		}
	}
	return s.UpsertInboxItems(items)
}

func (s *Store) ListLinkCandidates() ([]model.LinkCandidate, error) {
	items, _, err := s.ListInboxItems(InboxFilter{Kind: "link", Limit: 500})
	return items, err
}

func (s *Store) SetLinkCandidateStatus(ids []int64, status string) error {
	return s.SetInboxStatus(ids, status)
}

func (s *Store) ResetQueuedLinkCandidates() (int64, error) {
	return s.ResetQueuedInboxItems()
}

func (s *Store) PruneAddedLinkCandidates(before string) (int64, error) {
	return s.PruneAddedInboxItems(before)
}

func (s *Store) SetLinkCandidateStatusByURLs(urls []string, status string) error {
	return s.SetInboxStatusByURLs(urls, status)
}

func (s *Store) DeleteLinkCandidates(ids []int64) error {
	return s.DeleteInboxItems(ids)
}
