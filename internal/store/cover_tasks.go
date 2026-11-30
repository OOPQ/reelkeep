package store

import (
	"time"
)

type CoverTask struct {
	Token     string `json:"token"`
	URL       string `json:"url"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	NextAt    string `json:"nextAt"`
	LastError string `json:"lastError"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func (s *Store) EnsureCoverTask(token, url string) error {
	token = s.ResolveToken(token)
	now := time.Now().Format("2006-01-02 15:04:05")
	// 新任务的 next_at 留空：ClaimCoverTasks 按 next_at 升序取，空串排最前，
	// 同一次抓取新加的条目会先出封面，不会排在几百条历史任务后面。
	_, err := s.db.Exec(`INSERT INTO cover_tasks(token,url,status,attempts,next_at,created_at,updated_at)
		VALUES(?,?,'pending',0,'',?,?)
		ON CONFLICT(token) DO UPDATE SET
			url=CASE WHEN excluded.url <> '' THEN excluded.url ELSE cover_tasks.url END,
			status=CASE WHEN cover_tasks.status='done' THEN 'pending' ELSE cover_tasks.status END,
			attempts=CASE WHEN cover_tasks.status='done' THEN 0 ELSE cover_tasks.attempts END,
			next_at=CASE WHEN cover_tasks.status='done' THEN excluded.next_at ELSE cover_tasks.next_at END,
			updated_at=excluded.updated_at`,
		token, url, now, now)
	return err
}

func (s *Store) ResetCoverTasksProcessing() error {
	_, err := s.db.Exec(`UPDATE cover_tasks SET status='pending', next_at=? WHERE status='processing'`,
		time.Now().Format("2006-01-02 15:04:05"))
	return err
}

func (s *Store) ResetFailedCoverTasks() error {
	_, err := s.db.Exec(`UPDATE cover_tasks SET status='pending', attempts=0, next_at='' WHERE status='failed'`)
	return err
}

// RequeueCoverTask turns a permanently-failed cover back into a pending task.
// It is used when the UI explicitly requests a missing cover again.
func (s *Store) RequeueCoverTask(token string) error {
	token = s.ResolveToken(token)
	_, err := s.db.Exec(`UPDATE cover_tasks SET status='pending', attempts=0, next_at='', updated_at=?
		WHERE token=? AND status IN ('failed','done')`,
		time.Now().Format("2006-01-02 15:04:05"), token)
	return err
}

func (s *Store) ClaimCoverTasks(now string, limit int) ([]CoverTask, error) {
	if limit <= 0 {
		limit = 3
	}
	rows, err := s.db.Query(`SELECT token,url,status,attempts,next_at,last_error,created_at,updated_at
		FROM cover_tasks WHERE status='pending' AND (next_at='' OR next_at <= ?)
		ORDER BY next_at LIMIT ?`, now, limit)
	if err != nil {
		return nil, err
	}
	var out []CoverTask
	for rows.Next() {
		var t CoverTask
		if err := rows.Scan(&t.Token, &t.URL, &t.Status, &t.Attempts, &t.NextAt, &t.LastError, &t.CreatedAt, &t.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, t := range out {
		if _, err := s.db.Exec(`UPDATE cover_tasks SET status='processing', updated_at=? WHERE token=?`, now, t.Token); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) FinishCoverTask(token, status string, attempts int, nextAt, lastError string) error {
	token = s.ResolveToken(token)
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(`UPDATE cover_tasks SET status=?, attempts=?, next_at=?, last_error=?, updated_at=? WHERE token=?`,
		status, attempts, nextAt, lastError, now, token)
	return err
}

func (s *Store) CoverTaskCounts() (pending, failed int, err error) {
	err = s.db.QueryRow(`SELECT
		COALESCE(SUM(CASE WHEN status IN ('pending','processing') THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status='failed' THEN 1 ELSE 0 END),0) FROM cover_tasks`).Scan(&pending, &failed)
	return
}
