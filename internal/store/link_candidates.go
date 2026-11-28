package store

import (
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

func (s *Store) UpsertLinkCandidates(items []model.LinkCandidate) ([]model.LinkCandidate, error) {
	now := time.Now().Format("2006-01-02 15:04:05")
	out := make([]model.LinkCandidate, 0, len(items))
	for _, it := range items {
		it.URL = strings.TrimSpace(it.URL)
		if it.URL == "" {
			continue
		}
		if it.Status == "" {
			it.Status = "pending"
		}
		if it.CreatedAt == "" {
			it.CreatedAt = now
		}
		it.UpdatedAt = now
		var id int64
		err := s.db.QueryRow(`INSERT INTO link_candidates
			(batch_id,url,source,title,page_url,media_url,token,uid,size,content_type,mode,online,range_ok,probe_error,error,status,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(url) DO UPDATE SET
				batch_id=excluded.batch_id, source=excluded.source, title=excluded.title,
				page_url=excluded.page_url, media_url=excluded.media_url, token=excluded.token,
				uid=excluded.uid, size=excluded.size, content_type=excluded.content_type,
				mode=excluded.mode, online=excluded.online, range_ok=excluded.range_ok,
				probe_error=excluded.probe_error, error=excluded.error,
				status=CASE WHEN link_candidates.status='added' THEN 'added' ELSE excluded.status END,
				updated_at=excluded.updated_at
			RETURNING id`,
			it.BatchID, it.URL, it.Source, it.Title, it.PageURL, it.MediaURL, it.Token, it.UID,
			it.Size, it.ContentType, it.Mode, boolInt(it.Online), boolInt(it.Range),
			it.ProbeError, it.Error, it.Status, it.CreatedAt, it.UpdatedAt).Scan(&id)
		if err != nil {
			return nil, err
		}
		it.ID = id
		out = append(out, it)
	}
	return out, nil
}

func (s *Store) ListLinkCandidates() ([]model.LinkCandidate, error) {
	rows, err := s.db.Query(`SELECT id,batch_id,url,source,title,page_url,media_url,token,uid,size,
		content_type,mode,online,range_ok,probe_error,error,status,created_at,updated_at
		FROM link_candidates ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.LinkCandidate
	for rows.Next() {
		var it model.LinkCandidate
		var online, ranges int
		if err := rows.Scan(&it.ID, &it.BatchID, &it.URL, &it.Source, &it.Title, &it.PageURL,
			&it.MediaURL, &it.Token, &it.UID, &it.Size, &it.ContentType, &it.Mode,
			&online, &ranges, &it.ProbeError, &it.Error, &it.Status, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		it.Online, it.Range = online != 0, ranges != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) SetLinkCandidateStatus(ids []int64, status string) error {
	if len(ids) == 0 {
		return nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	args := make([]any, 0, len(ids)+2)
	args = append(args, status, now)
	marks := make([]string, 0, len(ids))
	for _, id := range ids {
		marks = append(marks, "?")
		args = append(args, id)
	}
	_, err := s.db.Exec("UPDATE link_candidates SET status=?, updated_at=? WHERE id IN ("+strings.Join(marks, ",")+")", args...)
	return err
}

func (s *Store) ResetQueuedLinkCandidates() (int64, error) {
	res, err := s.db.Exec(`UPDATE link_candidates SET status='pending', updated_at=? WHERE status='queued'`,
		time.Now().Format("2006-01-02 15:04:05"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) PruneAddedLinkCandidates(before string) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM link_candidates WHERE status='added' AND updated_at < ?`, before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) SetLinkCandidateStatusByURLs(urls []string, status string) error {
	if len(urls) == 0 {
		return nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	marks := make([]string, 0, len(urls))
	args := make([]any, 0, len(urls)+2)
	args = append(args, status, now)
	for _, u := range urls {
		if u = strings.TrimSpace(u); u == "" {
			continue
		}
		marks = append(marks, "?")
		args = append(args, u)
	}
	if len(marks) == 0 {
		return nil
	}
	_, err := s.db.Exec("UPDATE link_candidates SET status=?, updated_at=? WHERE url IN ("+strings.Join(marks, ",")+")", args...)
	return err
}

func (s *Store) DeleteLinkCandidates(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	marks := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		marks = append(marks, "?")
		args = append(args, id)
	}
	_, err := s.db.Exec("DELETE FROM link_candidates WHERE id IN ("+strings.Join(marks, ",")+")", args...)
	return err
}
