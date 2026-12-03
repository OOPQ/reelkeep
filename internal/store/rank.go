package store

import (
	"database/sql"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

func ensureRankSchema(q queryer) error {
	_, err := q.Exec(`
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
  source_id TEXT NOT NULL DEFAULT '',
  chart_key TEXT NOT NULL DEFAULT '',
  origin TEXT NOT NULL DEFAULT '',
  enabled INTEGER NOT NULL DEFAULT 1,
  favorite INTEGER NOT NULL DEFAULT 0,
  hidden INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0,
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
	if has, err := hasColumn(q, "rank_entries", "cover_url"); err != nil {
		return err
	} else if !has {
		if _, err = q.Exec(`ALTER TABLE rank_entries ADD COLUMN cover_url TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	for _, col := range []string{"favorite", "hidden", "deleted"} {
		if has, err := hasColumn(q, "rank_charts", col); err != nil {
			return err
		} else if !has {
			if _, err := q.Exec(`ALTER TABLE rank_charts ADD COLUMN ` + col + ` INTEGER NOT NULL DEFAULT 0`); err != nil {
				return err
			}
		}
	}
	for _, col := range []string{"source_id", "chart_key", "origin"} {
		if has, err := hasColumn(q, "rank_charts", col); err != nil {
			return err
		} else if !has {
			if _, err := q.Exec(`ALTER TABLE rank_charts ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
	}
	if has, err := hasColumn(q, "rank_charts", "auto_mode"); err != nil {
		return err
	} else if !has {
		if _, err := q.Exec(`ALTER TABLE rank_charts ADD COLUMN auto_mode TEXT NOT NULL DEFAULT 'off'`); err != nil {
			return err
		}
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
	if strings.TrimSpace(c.AutoMode) == "" {
		if old, ok, err := s.GetRankChart(c.ID); err == nil && ok {
			c.AutoMode = old.AutoMode
		}
	}
	saveMode := normalizeAutoMode(c.AutoMode)
	_, err := s.db.Exec(`INSERT INTO rank_charts
		(id,name,provider,engine,kind,period,region,category,url_template,config,source_id,chart_key,origin,auto_mode,enabled,favorite,hidden,deleted,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		  name=excluded.name, provider=excluded.provider, engine=excluded.engine,
		  kind=excluded.kind, period=excluded.period, region=excluded.region,
		  category=excluded.category, url_template=excluded.url_template,
		  config=excluded.config, source_id=excluded.source_id, chart_key=excluded.chart_key,
		  origin=excluded.origin, auto_mode=excluded.auto_mode,
		  enabled=excluded.enabled, favorite=excluded.favorite, hidden=excluded.hidden,
		  deleted=excluded.deleted,
		  updated_at=excluded.updated_at`,
		c.ID, c.Name, c.Provider, c.Engine, c.Kind, c.Period, c.Region, c.Category,
		c.URLTemplate, c.Config, c.SourceID, c.ChartKey, c.Origin, saveMode,
		boolInt(c.Enabled), boolInt(c.Favorite), boolInt(c.Hidden), boolInt(c.Deleted), now, now)
	return err
}

func normalizeAutoMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "inbox", "download":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "off"
	}
}

// SetRankChartAutoMode 更新榜单抓取后的自动处理模式。
func (s *Store) SetRankChartAutoMode(id, mode string) (bool, error) {
	res, err := s.db.Exec(`UPDATE rank_charts SET auto_mode=?, updated_at=? WHERE id=?`,
		normalizeAutoMode(mode), time.Now().Format("2006-01-02 15:04:05"), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) ListRankCharts() ([]model.RankChart, error) {
	return s.listRankCharts(`WHERE hidden=0 ORDER BY name, id`)
}

// ListRankChartsIncludingDeleted 返回正常榜单 + 用户删除的榜单。
// 只被 source 临时隐藏（deleted=0）的榜单仍然不返回。
func (s *Store) ListRankChartsIncludingDeleted() ([]model.RankChart, error) {
	return s.listRankCharts(`WHERE hidden=0 OR deleted=1 ORDER BY name, id`)
}

func (s *Store) listRankCharts(where string) ([]model.RankChart, error) {
	rows, err := s.db.Query(`SELECT id,name,provider,engine,kind,period,region,category,url_template,config,source_id,chart_key,origin,auto_mode,enabled,favorite,hidden,deleted,created_at,updated_at
		FROM rank_charts ` + where)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.RankChart
	for rows.Next() {
		var c model.RankChart
		var enabled, favorite, hidden, deleted int
		if err := rows.Scan(&c.ID, &c.Name, &c.Provider, &c.Engine, &c.Kind, &c.Period,
			&c.Region, &c.Category, &c.URLTemplate, &c.Config, &c.SourceID, &c.ChartKey, &c.Origin, &c.AutoMode,
			&enabled, &favorite, &hidden, &deleted, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Enabled = enabled != 0
		c.Favorite = favorite != 0
		c.Hidden = hidden != 0
		c.Deleted = deleted != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetRankChart(id string) (model.RankChart, bool, error) {
	var c model.RankChart
	var enabled, favorite, hidden, deleted int
	err := s.db.QueryRow(`SELECT id,name,provider,engine,kind,period,region,category,url_template,config,source_id,chart_key,origin,auto_mode,enabled,favorite,hidden,deleted,created_at,updated_at
		FROM rank_charts WHERE id=?`, id).Scan(&c.ID, &c.Name, &c.Provider, &c.Engine, &c.Kind,
		&c.Period, &c.Region, &c.Category, &c.URLTemplate, &c.Config, &c.SourceID, &c.ChartKey, &c.Origin, &c.AutoMode, &enabled, &favorite, &hidden, &deleted, &c.CreatedAt, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	c.Enabled = enabled != 0
	c.Favorite = favorite != 0
	c.Hidden = hidden != 0
	c.Deleted = deleted != 0
	return c, true, nil
}

// DeleteRankChart 软删除：从正常列表移入“已删除”，保留快照供恢复；
// purge=true 时彻底删除榜单定义和全部快照。
func (s *Store) DeleteRankChart(id string, purge bool) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	now := time.Now().Format("2006-01-02 15:04:05")

	if purge {
		res, err := tx.Exec(`DELETE FROM rank_charts WHERE id=?`, id)
		if err != nil {
			return false, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return false, nil
		}
		if _, err := tx.Exec(`DELETE FROM rank_entries WHERE snapshot_id IN (SELECT id FROM rank_snapshots WHERE chart_id=?)`, id); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`DELETE FROM rank_snapshots WHERE chart_id=?`, id); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}

	res, err := tx.Exec(`UPDATE rank_charts
		SET hidden=1, deleted=1, enabled=0, favorite=0, updated_at=?
		WHERE id=? AND deleted=0`, now, id)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	return true, tx.Commit()
}

// RestoreRankChart 把用户删除的榜单恢复到正常列表；恢复后保持停用，避免自动抓取。
func (s *Store) RestoreRankChart(id string) (bool, error) {
	res, err := s.db.Exec(`UPDATE rank_charts
		SET hidden=0, deleted=0, enabled=0, updated_at=?
		WHERE id=? AND deleted=1`, time.Now().Format("2006-01-02 15:04:05"), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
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

// UpdateSourceCharts 批量更新某个源生成的榜单状态。
func (s *Store) UpdateSourceCharts(sourceID string, enabled *bool, hidden *bool) error {
	if strings.TrimSpace(sourceID) == "" {
		return nil
	}
	set := []string{}
	args := []any{}
	if enabled != nil {
		set = append(set, "enabled=?")
		args = append(args, boolInt(*enabled))
	}
	if hidden != nil {
		set = append(set, "hidden=?")
		args = append(args, boolInt(*hidden))
	}
	if len(set) == 0 {
		return nil
	}
	args = append(args, sourceID)
	_, err := s.db.Exec("UPDATE rank_charts SET "+strings.Join(set, ", ")+" WHERE source_id=?", args...)
	return err
}

// SetSourceChartsVisible 只更新指定 rank key 的隐藏状态，避免旧 rank 重新出现。
func (s *Store) SetSourceChartsVisible(sourceID string, keys []string, hidden bool) error {
	if strings.TrimSpace(sourceID) == "" || len(keys) == 0 {
		return nil
	}
	ph := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys)+2)
	args = append(args, boolInt(hidden), sourceID)
	for _, k := range keys {
		ph = append(ph, "?")
		args = append(args, k)
	}
	_, err := s.db.Exec("UPDATE rank_charts SET hidden=? WHERE source_id=? AND chart_key IN ("+strings.Join(ph, ",")+")", args...)
	return err
}

// HideSourceChartsExcept 隐藏某个源已经不再提供的榜单，但保留已删除 rank 的
// 隐藏状态，避免重启时把用户删掉的榜单自动恢复。
func (s *Store) HideSourceChartsExcept(sourceID string, keys []string) error {
	if strings.TrimSpace(sourceID) == "" {
		return nil
	}
	if len(keys) == 0 {
		_, err := s.db.Exec("UPDATE rank_charts SET hidden=1 WHERE source_id=?", sourceID)
		return err
	}
	ph := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys)+1)
	args = append(args, sourceID)
	for _, k := range keys {
		ph = append(ph, "?")
		args = append(args, k)
	}
	_, err := s.db.Exec("UPDATE rank_charts SET hidden=1 WHERE source_id=? AND chart_key NOT IN ("+strings.Join(ph, ",")+")", args...)
	return err
}

// UnhideSourceCharts 恢复源当前提供、但未被用户删除的榜单。
// 源被移除或某个 rank 暂时消失后重新出现时，不需要用户手动恢复。
func (s *Store) UnhideSourceCharts(sourceID string, keys []string) error {
	if strings.TrimSpace(sourceID) == "" || len(keys) == 0 {
		return nil
	}
	ph := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys)+1)
	args = append(args, sourceID)
	for _, k := range keys {
		ph = append(ph, "?")
		args = append(args, k)
	}
	_, err := s.db.Exec("UPDATE rank_charts SET hidden=0 WHERE source_id=? AND deleted=0 AND chart_key IN ("+strings.Join(ph, ",")+")", args...)
	return err
}

func (s *Store) SetRankChartFavorite(id string, favorite bool) (bool, error) {
	res, err := s.db.Exec(`UPDATE rank_charts SET favorite=?, updated_at=? WHERE id=? AND hidden=0`,
		boolInt(favorite), time.Now().Format("2006-01-02 15:04:05"), id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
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

func (s *Store) UpdateRankEntryCover(snapshotID int64, token, cover string) error {
	_, err := s.db.Exec(`UPDATE rank_entries SET cover_url=? WHERE snapshot_id=? AND token=?`,
		cover, snapshotID, token)
	return err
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
