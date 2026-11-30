package store

import (
	"database/sql"
	"strings"
	"time"
)

// CoverAsset is the single source of truth for a cover's lifecycle.
type CoverAsset struct {
	UID        string
	SourceURL  string
	SourceKind string
	State      string
	Version    string
	FilePath   string
	MIME       string
	Width      int
	Height     int
	Bytes      int64
	Attempts   int
	RetryAt    string
	LastError  string
	CreatedAt  string
	UpdatedAt  string
}

func (s *Store) EnsureCoverAsset(uid, sourceURL, sourceKind string) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return nil
	}
	if sourceKind == "" {
		sourceKind = "remote"
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(`INSERT INTO cover_assets
		(uid,source_url,source_kind,state,created_at,updated_at)
		VALUES(?,?,?,'queued',?,?)
		ON CONFLICT(uid) DO UPDATE SET
			source_url=CASE WHEN excluded.source_url <> '' THEN excluded.source_url ELSE cover_assets.source_url END,
			source_kind=CASE WHEN excluded.source_url <> '' THEN excluded.source_kind ELSE cover_assets.source_kind END,
			state=CASE WHEN cover_assets.state IN ('failed','unavailable') THEN 'queued' ELSE cover_assets.state END,
			attempts=CASE WHEN cover_assets.state IN ('failed','unavailable') THEN 0 ELSE cover_assets.attempts END,
			retry_at=CASE WHEN cover_assets.state IN ('failed','unavailable') THEN '' ELSE cover_assets.retry_at END,
			updated_at=excluded.updated_at`,
		uid, strings.TrimSpace(sourceURL), sourceKind, now, now)
	return err
}

func (s *Store) SetCoverAssetReady(uid, version, filePath, mime string, bytes int64) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(`INSERT INTO cover_assets
		(uid,state,version,file_path,mime,bytes,attempts,retry_at,last_error,created_at,updated_at)
		VALUES(?,'ready',?,?,?,?,0,'','',?,?)
		ON CONFLICT(uid) DO UPDATE SET
			state='ready', version=excluded.version, file_path=excluded.file_path,
			mime=excluded.mime, bytes=excluded.bytes, attempts=0, retry_at='',
			last_error='', updated_at=excluded.updated_at`,
		uid, version, filePath, mime, bytes, now, now)
	return err
}

func (s *Store) SetCoverAssetState(uid, state, retryAt, lastError string, attempts int) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return nil
	}
	_, err := s.db.Exec(`UPDATE cover_assets SET state=?, retry_at=?, last_error=?, attempts=?, updated_at=?
		WHERE uid=?`,
		state, retryAt, lastError, attempts, time.Now().Format("2006-01-02 15:04:05"), uid)
	return err
}

func (s *Store) RetryCoverAsset(uid string) error {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return nil
	}
	_, err := s.db.Exec(`UPDATE cover_assets SET state='queued', attempts=0, retry_at='', updated_at=?
		WHERE uid=?`, time.Now().Format("2006-01-02 15:04:05"), uid)
	return err
}

func (s *Store) CoverAsset(uid string) (CoverAsset, bool, error) {
	var a CoverAsset
	err := s.db.QueryRow(`SELECT uid,source_url,source_kind,state,version,file_path,mime,
		width,height,bytes,attempts,retry_at,last_error,created_at,updated_at
		FROM cover_assets WHERE uid=?`, strings.TrimSpace(uid)).Scan(
		&a.UID, &a.SourceURL, &a.SourceKind, &a.State, &a.Version, &a.FilePath, &a.MIME,
		&a.Width, &a.Height, &a.Bytes, &a.Attempts, &a.RetryAt, &a.LastError, &a.CreatedAt, &a.UpdatedAt)
	if err == sql.ErrNoRows {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	return a, true, nil
}

func (s *Store) CoverAssets(uids []string) (map[string]CoverAsset, error) {
	out := make(map[string]CoverAsset, len(uids))
	unique := make([]string, 0, len(uids))
	seen := make(map[string]bool, len(uids))
	for _, uid := range uids {
		uid = strings.TrimSpace(uid)
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		unique = append(unique, uid)
	}
	for start := 0; start < len(unique); start += 400 {
		end := start + 400
		if end > len(unique) {
			end = len(unique)
		}
		chunk := unique[start:end]
		args := make([]any, len(chunk))
		marks := make([]string, len(chunk))
		for i, uid := range chunk {
			args[i] = uid
			marks[i] = "?"
		}
		rows, err := s.db.Query(`SELECT uid,source_url,source_kind,state,version,file_path,mime,
			width,height,bytes,attempts,retry_at,last_error,created_at,updated_at
			FROM cover_assets WHERE uid IN (`+strings.Join(marks, ",")+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a CoverAsset
			if err := rows.Scan(&a.UID, &a.SourceURL, &a.SourceKind, &a.State, &a.Version, &a.FilePath, &a.MIME,
				&a.Width, &a.Height, &a.Bytes, &a.Attempts, &a.RetryAt, &a.LastError, &a.CreatedAt, &a.UpdatedAt); err != nil {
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

func (s *Store) ClaimCoverAssets(now string, limit int) ([]CoverAsset, error) {
	if limit <= 0 {
		limit = 4
	}
	rows, err := s.db.Query(`SELECT uid,source_url,source_kind,state,version,file_path,mime,
		width,height,bytes,attempts,retry_at,last_error,created_at,updated_at
		FROM cover_assets
		WHERE state IN ('queued','retry') AND (retry_at='' OR retry_at <= ?)
		ORDER BY retry_at LIMIT ?`, now, limit)
	if err != nil {
		return nil, err
	}
	var out []CoverAsset
	for rows.Next() {
		var a CoverAsset
		if err := rows.Scan(&a.UID, &a.SourceURL, &a.SourceKind, &a.State, &a.Version, &a.FilePath, &a.MIME,
			&a.Width, &a.Height, &a.Bytes, &a.Attempts, &a.RetryAt, &a.LastError, &a.CreatedAt, &a.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	_ = rows.Close()
	for _, a := range out {
		_, _ = s.db.Exec(`UPDATE cover_assets SET state='fetching', updated_at=? WHERE uid=?`, now, a.UID)
	}
	return out, nil
}

func (s *Store) MigrateCoverAssets() error {
	ok, err := s.hasTable(s.db, "cover_tasks")
	if err != nil || !ok {
		return err
	}
	_, err = s.db.Exec(`INSERT OR IGNORE INTO cover_assets
		(uid,source_url,state,attempts,retry_at,last_error,created_at,updated_at)
		SELECT i.uid, ct.url,
			CASE WHEN ct.status IN ('failed') THEN 'retry' ELSE 'queued' END,
			ct.attempts, ct.next_at, ct.last_error, ct.created_at, ct.updated_at
		FROM cover_tasks ct JOIN items i ON i.token=ct.token
		WHERE i.uid <> ''`)
	return err
}
