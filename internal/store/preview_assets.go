package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

type PreviewAsset struct {
	UID         string
	SourcePath  string
	SourceSize  int64
	SourceMtime string
	State       string
	Format      string
	Version     string
	FilePath    string
	MIME        string
	DurationMS  int64
	Width       int
	Height      int
	Bytes       int64
	StartMS     int64
	Attempts    int
	RetryAt     string
	LastError   string
	LastAccess  string
	CreatedAt   string
	UpdatedAt   string
}

func ensurePreviewPriority(q queryer) error {
	rows, err := q.Query("PRAGMA table_info(preview_assets)")
	if err != nil {
		return err
	}
	has := false
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err == nil && name == "priority" {
			has = true
		}
	}
	_ = rows.Close()
	if has {
		return nil
	}
	_, err = q.Exec("ALTER TABLE preview_assets ADD COLUMN priority INTEGER DEFAULT 0")
	return err
}

func (s *Store) EnsurePreviewAsset(uid, sourcePath string, size int64, mtime string) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(`INSERT INTO preview_assets
		(uid,source_path,source_size,source_mtime,state,created_at,updated_at)
		VALUES(?,?,?,?,'queued',?,?)
		ON CONFLICT(uid) DO UPDATE SET
			source_path=excluded.source_path,
			source_size=excluded.source_size,
			source_mtime=excluded.source_mtime,
			state=CASE
				WHEN preview_assets.source_size <> excluded.source_size
				  OR preview_assets.source_mtime <> excluded.source_mtime
				  OR preview_assets.state IN ('failed','unavailable')
				THEN 'queued' ELSE preview_assets.state END,
			attempts=CASE
				WHEN preview_assets.source_size <> excluded.source_size
				  OR preview_assets.source_mtime <> excluded.source_mtime
				  OR preview_assets.state IN ('failed','unavailable')
				THEN 0 ELSE preview_assets.attempts END,
			retry_at=CASE
				WHEN preview_assets.source_size <> excluded.source_size
				  OR preview_assets.source_mtime <> excluded.source_mtime
				  OR preview_assets.state IN ('failed','unavailable')
				THEN '' ELSE preview_assets.retry_at END,
			updated_at=excluded.updated_at`,
		uid, sourcePath, size, mtime, now, now)
	return err
}

func (s *Store) PreviewAsset(uid string) (PreviewAsset, bool, error) {
	var a PreviewAsset
	err := s.db.QueryRow(`SELECT uid,source_path,source_size,source_mtime,state,format,version,
		file_path,mime,duration_ms,width,height,bytes,start_ms,attempts,retry_at,last_error,
		last_access,created_at,updated_at FROM preview_assets WHERE uid=?`, uid).Scan(
		&a.UID, &a.SourcePath, &a.SourceSize, &a.SourceMtime, &a.State, &a.Format, &a.Version,
		&a.FilePath, &a.MIME, &a.DurationMS, &a.Width, &a.Height, &a.Bytes, &a.StartMS,
		&a.Attempts, &a.RetryAt, &a.LastError, &a.LastAccess, &a.CreatedAt, &a.UpdatedAt)
	if err == sql.ErrNoRows {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	return a, true, nil
}

func (s *Store) PreviewAssets(uids []string) (map[string]PreviewAsset, error) {
	out := make(map[string]PreviewAsset, len(uids))
	unique := make([]string, 0, len(uids))
	seen := map[string]bool{}
	for _, uid := range uids {
		uid = strings.TrimSpace(uid)
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		unique = append(unique, uid)
	}
	for start := 0; start < len(unique); start += 300 {
		end := start + 300
		if end > len(unique) {
			end = len(unique)
		}
		chunk := unique[start:end]
		marks := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, uid := range chunk {
			marks[i] = "?"
			args[i] = uid
		}
		rows, err := s.db.Query(`SELECT uid,source_path,source_size,source_mtime,state,format,version,
			file_path,mime,duration_ms,width,height,bytes,start_ms,attempts,retry_at,last_error,
			last_access,created_at,updated_at FROM preview_assets WHERE uid IN (`+strings.Join(marks, ",")+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a PreviewAsset
			if err := rows.Scan(&a.UID, &a.SourcePath, &a.SourceSize, &a.SourceMtime, &a.State, &a.Format, &a.Version,
				&a.FilePath, &a.MIME, &a.DurationMS, &a.Width, &a.Height, &a.Bytes, &a.StartMS,
				&a.Attempts, &a.RetryAt, &a.LastError, &a.LastAccess, &a.CreatedAt, &a.UpdatedAt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			out[a.UID] = a
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return out, nil
}

func (s *Store) PrioritizePreviewAsset(uid string) error {
	_, err := s.db.Exec(`UPDATE preview_assets SET priority=1 WHERE uid=?`, uid)
	return err
}

func (s *Store) ClaimPreviewAssets(now string, limit int) ([]PreviewAsset, error) {
	if limit <= 0 {
		limit = 2
	}
	rows, err := s.db.Query(`SELECT uid,source_path,source_size,source_mtime,state,format,version,
		file_path,mime,duration_ms,width,height,bytes,start_ms,attempts,retry_at,last_error,
		last_access,created_at,updated_at FROM preview_assets
		WHERE state IN ('queued','retry') AND (retry_at='' OR retry_at <= ?)
		ORDER BY priority DESC, retry_at LIMIT ?`, now, limit)
	if err != nil {
		return nil, err
	}
	var out []PreviewAsset
	for rows.Next() {
		var a PreviewAsset
		if err := rows.Scan(&a.UID, &a.SourcePath, &a.SourceSize, &a.SourceMtime, &a.State, &a.Format, &a.Version,
			&a.FilePath, &a.MIME, &a.DurationMS, &a.Width, &a.Height, &a.Bytes, &a.StartMS,
			&a.Attempts, &a.RetryAt, &a.LastError, &a.LastAccess, &a.CreatedAt, &a.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	_ = rows.Close()
	for _, a := range out {
		_, _ = s.db.Exec(`UPDATE preview_assets SET state='fetching', updated_at=? WHERE uid=?`, now, a.UID)
	}
	return out, nil
}

func (s *Store) FinishPreviewAsset(uid, state, version, filePath string, durationMS int64, width, height int, bytes int64, attempts int, retryAt, lastError string) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return nil
	}
	format, mime := "gif", "image/gif"
	if strings.EqualFold(filepath.Ext(filePath), ".mp4") {
		format, mime = "mp4", "video/mp4"
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(`UPDATE preview_assets SET state=?, format=?, version=?, file_path=?, mime=?,
		duration_ms=?, width=?, height=?, bytes=?, attempts=?, retry_at=?, last_error=?,
		last_access=?, updated_at=? WHERE uid=?`,
		state, format, version, filePath, mime, durationMS, width, height, bytes, attempts, retryAt, lastError,
		now, now, uid)
	return err
}

func (s *Store) DeletePreviewAsset(uid string) error {
	_, err := s.db.Exec(`DELETE FROM preview_assets WHERE uid=?`, uid)
	return err
}

func (s *Store) ClearPreviewAssets() error {
	_, err := s.db.Exec(`DELETE FROM preview_assets`)
	return err
}

func (s *Store) RetryPreviewAsset(uid string) error {
	_, err := s.db.Exec(`UPDATE preview_assets SET state='queued', attempts=0, retry_at='', updated_at=?
		WHERE uid=?`, time.Now().Format("2006-01-02 15:04:05"), uid)
	return err
}

func (s *Store) TouchPreviewAsset(uid string) {
	_, _ = s.db.Exec(`UPDATE preview_assets SET last_access=? WHERE uid=?`,
		time.Now().Format("2006-01-02 15:04:05"), uid)
}

// CleanupPreviewAssets removes old records; file removal is handled by the API
// worker so missing files never break the database transaction.
func (s *Store) CleanupPreviewAssets(before string) ([]PreviewAsset, error) {
	rows, err := s.db.Query(`SELECT uid,file_path FROM preview_assets
		WHERE last_access <> '' AND last_access < ? AND state='ready'`, before)
	if err != nil {
		return nil, err
	}
	var out []PreviewAsset
	for rows.Next() {
		var a PreviewAsset
		if err := rows.Scan(&a.UID, &a.FilePath); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	_ = rows.Close()
	for _, a := range out {
		_, _ = s.db.Exec(`DELETE FROM preview_assets WHERE uid=?`, a.UID)
	}
	return out, nil
}
