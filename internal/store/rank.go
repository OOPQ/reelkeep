package store

import (
	"database/sql"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

func (s *Store) ensureRankSchema() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS rank_charts (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL DEFAULT '',
  engine TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL DEFAULT 'numeric',
  period TEXT NOT NULL DEFAULT '',
  region TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT '',
  url_template TEXT NOT NULL DEFAULT '',
  config TEXT NOT NULL DEFAULT '',
  enabled INTEGER NOT NULL DEFAULT 1,
  hidden INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS rank_snapshots (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  chart_id TEXT NOT NULL,
  captured_at TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'ok',
  total INTEGER NOT NULL DEFAULT 0,
  content_hash TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '',
  job_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_rank_snapshots_chart ON rank_snapshots(chart_id, id DESC);
CREATE TABLE IF NOT EXISTS rank_entries (
  snapshot_id INTEGER NOT NULL,
  rank INTEGER NOT NULL,
  token TEXT NOT NULL,
  uid TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  page_url TEXT NOT NULL DEFAULT '',
  cover_url TEXT NOT NULL DEFAULT '',
  score REAL NOT NULL DEFAULT 0,
  extra TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (snapshot_id, rank)
);
CREATE INDEX IF NOT EXISTS idx_rank_entries_token ON rank_entries(token);
CREATE INDEX IF NOT EXISTS idx_rank_entries_uid ON rank_entries(uid);
`)
	if err != nil {
		return err
	}
	if has, err := s.hasColumn("rank_entries", "cover_url"); err != nil {
		return err
	} else if !has {
		if _, err = s.db.Exec(`ALTER TABLE rank_entries ADD COLUMN cover_url TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if has, err := s.hasColumn("rank_charts", "hidden"); err != nil {
		return err
	} else if !has {
		_, err = s.db.Exec(`ALTER TABLE rank_charts ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0`)
		return err
	}
	return nil
}

func (s *Store) SaveRankChart(c model.RankChart) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	if c.ID == "" {
		return sql.ErrNoRows
	}
	if c.Kind == "" {
		c.Kind = "numeric"
	}
	_, err := s.db.Exec(`INSERT INTO rank_charts
		(id,name,provider,engine,kind,period,region,category,url_template,config,enabled,hidden,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		  name=excluded.name, provider=excluded.provider, engine=excluded.engine,
		  kind=excluded.kind, period=excluded.period, region=excluded.region,
		  category=excluded.category, url_template=excluded.url_template,
		  config=excluded.config, enabled=excluded.enabled, hidden=excluded.hidden,
		  updated_at=excluded.updated_at`,
		c.ID, c.Name, c.Provider, c.Engine, c.Kind, c.Period, c.Region, c.Category,
		c.URLTemplate, c.Config, boolInt(c.Enabled), boolInt(c.Hidden), now, now)
	return err
}

func (s *Store) ListRankCharts() ([]model.RankChart, error) {
	rows, err := s.db.Query(`SELECT id,name,provider,engine,kind,period,region,category,url_template,config,enabled,hidden,created_at,updated_at
		FROM rank_charts WHERE hidden=0 ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.RankChart
	for rows.Next() {
		var c model.RankChart
		var enabled, hidden int
		if err := rows.Scan(&c.ID, &c.Name, &c.Provider, &c.Engine, &c.Kind, &c.Period,
			&c.Region, &c.Category, &c.URLTemplate, &c.Config, &enabled, &hidden, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Enabled = enabled != 0
		c.Hidden = hidden != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetRankChart(id string) (model.RankChart, bool, error) {
	var c model.RankChart
	var enabled, hidden int
	err := s.db.QueryRow(`SELECT id,name,provider,engine,kind,period,region,category,url_template,config,enabled,hidden,created_at,updated_at
		FROM rank_charts WHERE id=?`, id).Scan(&c.ID, &c.Name, &c.Provider, &c.Engine, &c.Kind,
		&c.Period, &c.Region, &c.Category, &c.URLTemplate, &c.Config, &enabled, &hidden, &c.CreatedAt, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	c.Enabled = enabled != 0
	c.Hidden = hidden != 0
	return c, true, nil
}

// DeleteRankChart 软删除：隐藏并停用；purge=true 时同时清空快照。
func (s *Store) DeleteRankChart(id string, purge bool) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE rank_charts SET hidden=1, enabled=0, updated_at=? WHERE id=?`,
		time.Now().Format("2006-01-02 15:04:05"), id)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if purge {
		if _, err := tx.Exec(`DELETE FROM rank_entries WHERE snapshot_id IN (SELECT id FROM rank_snapshots WHERE chart_id=?)`, id); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`DELETE FROM rank_snapshots WHERE chart_id=?`, id); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

// ClearRankSnapshots 只清空榜单历史，保留榜单定义。
func (s *Store) ClearRankSnapshots(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM rank_entries WHERE snapshot_id IN (SELECT id FROM rank_snapshots WHERE chart_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM rank_snapshots WHERE chart_id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RenameRankChart(id, name string) (bool, error) {
	res, err := s.db.Exec(`UPDATE rank_charts SET name=?, updated_at=? WHERE id=? AND hidden=0`,
		name, time.Now().Format("2006-01-02 15:04:05"), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) SaveRankSnapshot(snap model.RankSnapshot) (int64, error) {
	if snap.CapturedAt == "" {
		snap.CapturedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	if snap.Status == "" {
		snap.Status = "ok"
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO rank_snapshots
		(chart_id,captured_at,status,total,content_hash,error,job_id) VALUES (?,?,?,?,?,?,?)`,
		snap.ChartID, snap.CapturedAt, snap.Status, snap.Total, snap.Hash, snap.Error, snap.JobID)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, e := range snap.Entries {
		if _, err := tx.Exec(`INSERT INTO rank_entries
			(snapshot_id,rank,token,uid,title,page_url,cover_url,score,extra) VALUES (?,?,?,?,?,?,?,?,?)`,
			id, e.Rank, e.Token, e.UID, e.Title, e.PageURL, e.CoverURL, e.Score, e.Extra); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) LatestRankSnapshot(chartID string) (model.RankSnapshot, bool, error) {
	var snap model.RankSnapshot
	err := s.db.QueryRow(`SELECT id,chart_id,captured_at,status,total,content_hash,error,job_id
		FROM rank_snapshots WHERE chart_id=? ORDER BY id DESC LIMIT 1`, chartID).Scan(
		&snap.ID, &snap.ChartID, &snap.CapturedAt, &snap.Status, &snap.Total,
		&snap.Hash, &snap.Error, &snap.JobID)
	if err == sql.ErrNoRows {
		return snap, false, nil
	}
	if err != nil {
		return snap, false, err
	}
	entries, err := s.loadRankEntries(snap.ID)
	if err != nil {
		return snap, false, err
	}
	snap.Entries = entries
	return snap, true, nil
}

func (s *Store) RankSnapshotByID(id int64) (model.RankSnapshot, bool, error) {
	var snap model.RankSnapshot
	err := s.db.QueryRow(`SELECT id,chart_id,captured_at,status,total,content_hash,error,job_id
		FROM rank_snapshots WHERE id=?`, id).Scan(
		&snap.ID, &snap.ChartID, &snap.CapturedAt, &snap.Status, &snap.Total,
		&snap.Hash, &snap.Error, &snap.JobID)
	if err == sql.ErrNoRows {
		return snap, false, nil
	}
	if err != nil {
		return snap, false, err
	}
	entries, err := s.loadRankEntries(id)
	if err != nil {
		return snap, false, err
	}
	snap.Entries = entries
	return snap, true, nil
}

func (s *Store) loadRankEntries(snapshotID int64) ([]model.RankEntry, error) {
	return s.loadRankEntriesPage(snapshotID, 0, 0)
}

func (s *Store) loadRankEntriesPage(snapshotID int64, offset, limit int) ([]model.RankEntry, error) {
	q := `SELECT rank,token,uid,title,page_url,cover_url,score,extra
		FROM rank_entries WHERE snapshot_id=? ORDER BY rank`
	args := []any{snapshotID}
	if limit > 0 {
		q += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.RankEntry
	for rows.Next() {
		var e model.RankEntry
		if err := rows.Scan(&e.Rank, &e.Token, &e.UID, &e.Title, &e.PageURL, &e.CoverURL, &e.Score, &e.Extra); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// RankEntriesPage 返回某快照的分页条目。
func (s *Store) RankEntriesPage(snapshotID int64, offset, limit int) ([]model.RankEntry, error) {
	return s.loadRankEntriesPage(snapshotID, offset, limit)
}

// RankEntryByToken 返回某快照里指定 token 的条目。
func (s *Store) RankEntryByToken(snapshotID int64, token string) (model.RankEntry, bool, error) {
	var e model.RankEntry
	err := s.db.QueryRow(`SELECT rank,token,uid,title,page_url,cover_url,score,extra
		FROM rank_entries WHERE snapshot_id=? AND token=? LIMIT 1`, snapshotID, token).Scan(
		&e.Rank, &e.Token, &e.UID, &e.Title, &e.PageURL, &e.CoverURL, &e.Score, &e.Extra)
	if err == sql.ErrNoRows {
		return e, false, nil
	}
	return e, err == nil, err
}

func (s *Store) ListRankSnapshots(chartID string, limit int) ([]model.RankSnapshot, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := s.db.Query(`SELECT id,chart_id,captured_at,status,total,content_hash,error,job_id
		FROM rank_snapshots WHERE chart_id=? ORDER BY id DESC LIMIT ?`, chartID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.RankSnapshot
	for rows.Next() {
		var snap model.RankSnapshot
		if err := rows.Scan(&snap.ID, &snap.ChartID, &snap.CapturedAt, &snap.Status, &snap.Total,
			&snap.Hash, &snap.Error, &snap.JobID); err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

func (s *Store) RankSnapshotBefore(chartID string, beforeID int64) (model.RankSnapshot, bool, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM rank_snapshots WHERE chart_id=? AND id<? ORDER BY id DESC LIMIT 1`,
		chartID, beforeID).Scan(&id)
	if err == sql.ErrNoRows {
		return model.RankSnapshot{}, false, nil
	}
	if err != nil {
		return model.RankSnapshot{}, false, err
	}
	return s.RankSnapshotByID(id)
}

func (s *Store) LatestRankHash(chartID string) (string, int64, error) {
	var hash string
	var id int64
	err := s.db.QueryRow(`SELECT COALESCE(content_hash,''), id FROM rank_snapshots
		WHERE chart_id=? ORDER BY id DESC LIMIT 1`, chartID).Scan(&hash, &id)
	if err == sql.ErrNoRows {
		return "", 0, nil
	}
	return hash, id, err
}
