// Package store 是台账的事实来源：SQLite（WAL）。
//
// 表和列与原版（PowerShell + System.Data.SQLite）完全一致，只允许「加列」，
// 不允许改名/改类型 —— 旧数据、ledger.csv 和前端都依赖这套契约。
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/jsonx"
	"github.com/OOPQ/reelkeep/internal/model"
)

// Store 包装一个 SQLite 连接。
type Store struct {
	db   *sql.DB
	cols string // "COALESCE(token,''),..."
}

// Open 打开（必要时创建）数据库。
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// 单写者：SQLite + WAL 下串行化最省心，也避免「database is locked」。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	s := &Store{db: db, cols: strings.Join(quotedCoalesce(), ", ")}
	if err := s.ensureSchema(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.rebuildFTSIfNeeded(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) rebuildFTSIfNeeded() error {
	var items, known int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM items").Scan(&items); err != nil {
		return err
	}
	_ = s.db.QueryRow("SELECT COALESCE((SELECT items FROM fts_meta LIMIT 1), -1)").Scan(&known)
	if items == known {
		return nil
	}
	if _, err := s.db.Exec("INSERT INTO items_fts(items_fts) VALUES('rebuild')"); err != nil {
		return err
	}
	_, err := s.db.Exec("DELETE FROM fts_meta")
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO fts_meta(items, rebuilt_at) VALUES(?, datetime('now'))", items)
	return err
}

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

// DB 暴露底层连接（给确实需要 SELECT 的包用）。
func (s *Store) DB() *sql.DB { return s.db }

func quotedCoalesce() []string {
	out := make([]string, len(model.Columns))
	for i, c := range model.Columns {
		out[i] = "COALESCE(" + c + ", '')"
	}
	return out
}

const schema = `CREATE TABLE IF NOT EXISTS items (
  token      TEXT PRIMARY KEY,
  uid        TEXT DEFAULT '',
  status     TEXT DEFAULT 'new',
  fav        TEXT DEFAULT '',
  rank       TEXT DEFAULT '',
  page       TEXT DEFAULT '',
  duration   TEXT DEFAULT '',
  seconds    TEXT DEFAULT '',
  res        TEXT DEFAULT '',
  views      TEXT DEFAULT '',
  likes      TEXT DEFAULT '',
  uploaded   TEXT DEFAULT '',
  url        TEXT DEFAULT '',
  page_url   TEXT DEFAULT '',
  site       TEXT DEFAULT '',
  source     TEXT DEFAULT '',
  source_id  TEXT DEFAULT '',
  title      TEXT DEFAULT '',
  cover_url  TEXT DEFAULT '',
  download_kind TEXT DEFAULT 'http',
  download_headers TEXT DEFAULT '',
  extra      TEXT DEFAULT '',
  first_seen TEXT DEFAULT '',
  last_seen  TEXT DEFAULT '',
  sent_at    TEXT DEFAULT '',
  note       TEXT DEFAULT '',
  file_name  TEXT DEFAULT '',
  file_path  TEXT DEFAULT '',
  file_size  TEXT DEFAULT '',
  file_date  TEXT DEFAULT '',
  play_count TEXT DEFAULT '',
  last_play  TEXT DEFAULT '',
  rating     TEXT DEFAULT '',
  recycled_at TEXT DEFAULT '',
  recycled_from TEXT DEFAULT '',
  file_added_at TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_items_status ON items(status);
CREATE INDEX IF NOT EXISTS idx_items_fav ON items(fav);
CREATE INDEX IF NOT EXISTS idx_items_source ON items(source);
CREATE INDEX IF NOT EXISTS idx_items_first_seen ON items(first_seen);
CREATE INDEX IF NOT EXISTS idx_items_last_play ON items(last_play);
CREATE INDEX IF NOT EXISTS idx_items_rating ON items(rating);
CREATE VIRTUAL TABLE IF NOT EXISTS items_fts USING fts5(
  token, title, source, site, note,
  content='items', content_rowid='rowid', tokenize='trigram'
);
CREATE TABLE IF NOT EXISTS deleted_tokens (
  token      TEXT PRIMARY KEY,
  source     TEXT DEFAULT '',
  title      TEXT DEFAULT '',
  deleted_at TEXT DEFAULT ''
);
CREATE TABLE IF NOT EXISTS collections (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL,
  color      TEXT DEFAULT '',
  created_at TEXT DEFAULT '',
  updated_at TEXT DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_collections_name ON collections(name COLLATE NOCASE);
CREATE TABLE IF NOT EXISTS tags (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL,
  color      TEXT DEFAULT '',
  created_at TEXT DEFAULT '',
  updated_at TEXT DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_name ON tags(name COLLATE NOCASE);
CREATE TABLE IF NOT EXISTS item_tags (
  tag_id   INTEGER NOT NULL,
  token    TEXT NOT NULL,
  item_uid TEXT DEFAULT '',
  added_at TEXT DEFAULT '',
  PRIMARY KEY (tag_id, token)
);
CREATE INDEX IF NOT EXISTS idx_item_tags_token ON item_tags(token);
CREATE TABLE IF NOT EXISTS collection_items (
  collection_id INTEGER NOT NULL,
  token         TEXT NOT NULL,
  item_uid      TEXT DEFAULT '',
  added_at      TEXT DEFAULT '',
  PRIMARY KEY (collection_id, token)
);
CREATE INDEX IF NOT EXISTS idx_collection_items_token ON collection_items(token);
CREATE TABLE IF NOT EXISTS audit_log (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  at      TEXT DEFAULT '',
  action  TEXT DEFAULT '',
  token   TEXT DEFAULT '',
  detail  TEXT DEFAULT ''
);
CREATE TABLE IF NOT EXISTS download_tasks (
  token          TEXT PRIMARY KEY,
  item_uid       TEXT DEFAULT '',
  source         TEXT DEFAULT '',
  source_id      TEXT DEFAULT '',
  url            TEXT DEFAULT '',
  mode           TEXT DEFAULT 'http',
  files          TEXT DEFAULT '[]',
  name           TEXT DEFAULT '',
  headers        TEXT DEFAULT '',
  use_auth       INTEGER DEFAULT 0,
  refresh_on_410 INTEGER DEFAULT 0,
  state          TEXT DEFAULT 'queued',
  bytes          INTEGER DEFAULT 0,
  total          INTEGER DEFAULT 0,
  error          TEXT DEFAULT '',
  added_at       TEXT DEFAULT '',
  started_at     TEXT DEFAULT '',
  finished_at    TEXT DEFAULT '',
  history        INTEGER DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_download_state ON download_tasks(state);
CREATE TABLE IF NOT EXISTS torrent_jobs (
  id           TEXT PRIMARY KEY,
  infohash     TEXT DEFAULT '',
  magnet       TEXT DEFAULT '',
  title        TEXT DEFAULT '',
  save_dir     TEXT DEFAULT '',
  state        TEXT DEFAULT 'queued',
  total_bytes  INTEGER DEFAULT 0,
  created_at   TEXT DEFAULT '',
  updated_at   TEXT DEFAULT ''
);
CREATE TABLE IF NOT EXISTS torrent_job_files (
  job_id       TEXT NOT NULL,
  file_index   INTEGER NOT NULL,
  path         TEXT DEFAULT '',
  length       INTEGER DEFAULT 0,
  selected     INTEGER DEFAULT 1,
  state        TEXT DEFAULT 'queued',
  bytes        INTEGER DEFAULT 0,
  error        TEXT DEFAULT '',
  media_token  TEXT DEFAULT '',
  PRIMARY KEY (job_id, file_index)
);
CREATE INDEX IF NOT EXISTS idx_job_files_job ON torrent_job_files(job_id);
CREATE TABLE IF NOT EXISTS dedupe_ignores (
  signature  TEXT PRIMARY KEY,
  tokens     TEXT DEFAULT '',
  created_at TEXT DEFAULT ''
);
CREATE TABLE IF NOT EXISTS inbox_items (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  dedupe_key   TEXT NOT NULL UNIQUE,
  kind         TEXT DEFAULT 'link',
  batch_id     TEXT DEFAULT '',
  batch_name   TEXT DEFAULT '',
  url          TEXT DEFAULT '',
  source       TEXT DEFAULT '',
  source_id    TEXT DEFAULT '',
  engine       TEXT DEFAULT '',
  origin       TEXT DEFAULT '',
  chart_id     TEXT DEFAULT '',
  chart_key    TEXT DEFAULT '',
  rank         TEXT DEFAULT '',
  title        TEXT DEFAULT '',
  page_url     TEXT DEFAULT '',
  media_url    TEXT DEFAULT '',
  cover_url    TEXT DEFAULT '',
  duration     TEXT DEFAULT '',
  seconds      TEXT DEFAULT '',
  token        TEXT DEFAULT '',
  uid          TEXT DEFAULT '',
  size         INTEGER DEFAULT 0,
  content_type TEXT DEFAULT '',
  mode         TEXT DEFAULT '',
  online       INTEGER DEFAULT 0,
  range_ok     INTEGER DEFAULT 0,
  probe_error  TEXT DEFAULT '',
  error        TEXT DEFAULT '',
  row_json     TEXT DEFAULT '',
  status       TEXT DEFAULT 'pending',
  created_at   TEXT DEFAULT '',
  updated_at   TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_inbox_items_status ON inbox_items(status, id);
CREATE INDEX IF NOT EXISTS idx_inbox_items_kind ON inbox_items(kind, status, id);
CREATE INDEX IF NOT EXISTS idx_inbox_items_url ON inbox_items(url);
CREATE TABLE IF NOT EXISTS cover_tasks (
  token       TEXT PRIMARY KEY,
  url         TEXT DEFAULT '',
  status      TEXT DEFAULT 'pending',
  attempts    INTEGER DEFAULT 0,
  next_at     TEXT DEFAULT '',
  last_error  TEXT DEFAULT '',
  created_at  TEXT DEFAULT '',
  updated_at  TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_cover_tasks_pending ON cover_tasks(status, next_at);

CREATE TABLE IF NOT EXISTS cover_assets (
  uid          TEXT PRIMARY KEY,
  source_url   TEXT DEFAULT '',
  source_kind  TEXT DEFAULT 'remote',
  state        TEXT NOT NULL DEFAULT 'queued',
  version      TEXT DEFAULT '',
  file_path    TEXT DEFAULT '',
  mime         TEXT DEFAULT 'image/jpeg',
  width        INTEGER DEFAULT 0,
  height       INTEGER DEFAULT 0,
  bytes        INTEGER DEFAULT 0,
  attempts     INTEGER DEFAULT 0,
  retry_at     TEXT DEFAULT '',
  last_error   TEXT DEFAULT '',
  created_at   TEXT DEFAULT '',
  updated_at   TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_cover_assets_due ON cover_assets(state, retry_at);

CREATE TABLE IF NOT EXISTS media_probe (
  uid TEXT PRIMARY KEY,
  token TEXT DEFAULT '',
  container TEXT DEFAULT '',
  video_codec TEXT DEFAULT '',
  width INTEGER DEFAULT 0,
  height INTEGER DEFAULT 0,
  fps REAL DEFAULT 0,
  bitrate INTEGER DEFAULT 0,
  audio_codec TEXT DEFAULT '',
  audio_channels INTEGER DEFAULT 0,
  audio_bitrate INTEGER DEFAULT 0,
  duration REAL DEFAULT 0,
  file_size INTEGER DEFAULT 0,
  probed_at TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS media_jobs (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL DEFAULT 'transcode',
  token TEXT NOT NULL DEFAULT '',
  uid TEXT DEFAULT '',
  state TEXT NOT NULL DEFAULT 'queued',
  preset TEXT DEFAULT '',
  input_path TEXT DEFAULT '',
  staging_path TEXT DEFAULT '',
  backup_path TEXT DEFAULT '',
  output_path TEXT DEFAULT '',
  old_size INTEGER DEFAULT 0,
  new_size INTEGER DEFAULT 0,
  old_mtime TEXT DEFAULT '',
  new_mtime TEXT DEFAULT '',
  progress REAL DEFAULT 0,
  speed TEXT DEFAULT '',
  error TEXT DEFAULT '',
  created_at TEXT DEFAULT '',
  started_at TEXT DEFAULT '',
  swapped_at TEXT DEFAULT '',
  finished_at TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_media_jobs_state ON media_jobs(state, created_at);
CREATE INDEX IF NOT EXISTS idx_media_jobs_token ON media_jobs(token, state);

CREATE TABLE IF NOT EXISTS preview_assets (
  uid          TEXT PRIMARY KEY,
  source_path  TEXT DEFAULT '',
  source_size  INTEGER DEFAULT 0,
  source_mtime TEXT DEFAULT '',
  state        TEXT NOT NULL DEFAULT 'queued',
  format       TEXT DEFAULT 'gif',
  version      TEXT DEFAULT '',
  file_path    TEXT DEFAULT '',
  mime         TEXT DEFAULT 'image/gif',
  duration_ms  INTEGER DEFAULT 0,
  width        INTEGER DEFAULT 0,
  height       INTEGER DEFAULT 0,
  bytes        INTEGER DEFAULT 0,
  start_ms     INTEGER DEFAULT 0,
  priority     INTEGER DEFAULT 0,
  attempts     INTEGER DEFAULT 0,
  retry_at     TEXT DEFAULT '',
  last_error   TEXT DEFAULT '',
  last_access  TEXT DEFAULT '',
  created_at   TEXT DEFAULT '',
  updated_at   TEXT DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_preview_assets_due ON preview_assets(state, retry_at);

CREATE TABLE IF NOT EXISTS app_meta (
  key   TEXT PRIMARY KEY,
  value TEXT DEFAULT ''
);CREATE TABLE IF NOT EXISTS fts_meta (
  items      INTEGER DEFAULT 0,
  rebuilt_at TEXT DEFAULT ''
);
`

var ftsTriggers = []string{
	`CREATE TRIGGER IF NOT EXISTS items_fts_ai AFTER INSERT ON items BEGIN
  INSERT INTO items_fts(rowid, token, title, source, site, note)
  VALUES (new.rowid, new.token, new.title, new.source, new.site, new.note);
END;`,
	`CREATE TRIGGER IF NOT EXISTS items_fts_ad AFTER DELETE ON items BEGIN
  INSERT INTO items_fts(items_fts, rowid, token, title, source, site, note)
  VALUES ('delete', old.rowid, old.token, old.title, old.source, old.site, old.note);
END;`,
	`CREATE TRIGGER IF NOT EXISTS items_fts_au AFTER UPDATE OF token, title, source, site, note ON items BEGIN
  INSERT INTO items_fts(items_fts, rowid, token, title, source, site, note)
  VALUES ('delete', old.rowid, old.token, old.title, old.source, old.site, old.note);
  INSERT INTO items_fts(rowid, token, title, source, site, note)
  VALUES (new.rowid, new.token, new.title, new.source, new.site, new.note);
END;`,
}

func (s *Store) ensureSchema() error {
	if err := s.migrateSchema(); err != nil {
		return err
	}
	// 历史数据没有真实入库时间：用文件修改时间近似，再退回首次抓取时间；
	// 已手动/新链路写入的值不会被覆盖。
	if _, err := s.db.Exec(`UPDATE items SET file_added_at = COALESCE(NULLIF(file_date,''), first_seen, '')
		WHERE COALESCE(file_added_at,'') = '' AND (COALESCE(file_name,'') <> '' OR COALESCE(file_path,'') <> '')`); err != nil {
		return err
	}
	// 数据修复保持幂等，和 schema 版本解耦：它们只补空值/合并历史脏数据。
	if err := s.migrateLinkCandidates(); err != nil {
		return err
	}
	if err := s.dedupeItems(); err != nil {
		return err
	}
	if err := s.backfillUIDs(); err != nil {
		return err
	}
	if err := s.backfillDeletedUIDs(); err != nil {
		return err
	}
	if err := s.backfillEngineOrigin(); err != nil {
		return err
	}
	if err := s.backfillTaskEngineOrigin(); err != nil {
		return err
	}
	return nil
}

// TagsByToken 批量返回每条数据的标签。
// MetaGet reads an application-level migration marker.
func (s *Store) MetaGet(key string) (string, bool) {
	var v string
	err := s.db.QueryRow("SELECT COALESCE(value,'') FROM app_meta WHERE key = ?", key).Scan(&v)
	return v, err == nil
}

// MetaSet writes an application-level migration marker.
func (s *Store) MetaSet(key, value string) error {
	_, err := s.db.Exec("INSERT INTO app_meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}

type DedupeIgnore struct {
	Signature string `json:"signature"`
	Tokens    string `json:"tokens"`
	CreatedAt string `json:"createdAt"`
}

// ListDedupeIgnoreRecords 返回已忽略分组的明细，供 UI 恢复。
func (s *Store) ListDedupeIgnoreRecords() ([]DedupeIgnore, error) {
	rows, err := s.db.Query("SELECT signature,tokens,created_at FROM dedupe_ignores ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DedupeIgnore, 0)
	for rows.Next() {
		var it DedupeIgnore
		if err := rows.Scan(&it.Signature, &it.Tokens, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// LoadDedupeIgnores 返回被标记为「不是重复」的分组签名。
func (s *Store) LoadDedupeIgnores() (map[string]bool, error) {
	rows, err := s.db.Query("SELECT signature FROM dedupe_ignores")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var sig string
		if err := rows.Scan(&sig); err != nil {
			return nil, err
		}
		out[sig] = true
	}
	return out, rows.Err()
}

// SaveDedupeIgnore 记录一个「不是重复」的分组。
func (s *Store) SaveDedupeIgnore(signature, tokens string) error {
	_, err := s.db.Exec(
		"INSERT INTO dedupe_ignores(signature,tokens,created_at) VALUES(?,?,?) ON CONFLICT(signature) DO UPDATE SET tokens=excluded.tokens, created_at=excluded.created_at",
		signature, tokens, time.Now().Format("2006-01-02 15:04:05"))
	return err
}

// DeleteDedupeIgnore 恢复一个被忽略的分组。
func (s *Store) DeleteDedupeIgnore(signature string) error {
	_, err := s.db.Exec("DELETE FROM dedupe_ignores WHERE signature = ?", signature)
	return err
}

func (s *Store) TagsByToken(tokens []string) (map[string][]model.TagRef, error) {
	out := map[string][]model.TagRef{}
	for start := 0; start < len(tokens); start += 400 {
		end := start + 400
		if end > len(tokens) {
			end = len(tokens)
		}
		part := tokens[start:end]
		args := make([]any, len(part))
		for i, t := range part {
			args[i] = t
		}
		placeholders := strings.TrimRight(strings.Repeat("?,", len(part)), ",")
		rows, err := s.db.Query(`SELECT i.token, c.id, c.name, COALESCE(c.color,'')
			FROM item_tags ci
			JOIN items i ON i.uid = ci.item_uid OR i.token = ci.token
			JOIN tags c ON c.id = ci.tag_id
			WHERE i.token IN (`+placeholders+`) ORDER BY c.name`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var token string
			var tag model.TagRef
			if err := rows.Scan(&token, &tag.ID, &tag.Name, &tag.Color); err == nil {
				out[token] = append(out[token], tag)
			}
		}
		rows.Close()
	}
	return out, nil
}

// MergeCollection 把 source 标签下的数据合并到 target，并删除 source。
func (s *Store) MergeCollection(source, target int64) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO collection_items(collection_id, token, item_uid, added_at)
		SELECT ?, token, item_uid, added_at FROM collection_items WHERE collection_id = ?`, target, source); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM collection_items WHERE collection_id = ?", source); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM collections WHERE id = ?", source); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE collections SET updated_at = ? WHERE id = ?", now, target); err != nil {
		return err
	}
	return tx.Commit()
}

// ClearHistory 清空播放历史字段，不影响文件。
func (s *Store) ClearHistory() error {
	_, err := s.db.Exec("UPDATE items SET last_play = '', play_count = '' WHERE last_play <> '' OR play_count <> ''")
	return err
}

// LoadRows 按插入顺序读取全部台账。
func (s *Store) LoadRows() ([]model.Row, error) {
	q := "SELECT " + s.cols + ", COALESCE(uid,'') FROM items ORDER BY rowid"
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Row, 0, 2048)
	for rows.Next() {
		var r model.Row
		dest := append(r.Ptrs(), &r.UID)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpsertRows 只写变化行（扫描每几秒触发一次，整表 upsert 是主要卡顿源）。
func (s *Store) UpsertRows(list []model.Row) error {
	if len(list) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := upsertRowsTx(tx, list); err != nil {
		return err
	}
	return tx.Commit()
}

func upsertRowsTx(tx *sql.Tx, list []model.Row) error {
	if len(list) == 0 {
		return nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(model.Columns)), ",")
	var setParts []string
	for _, c := range model.Columns {
		if c == "token" {
			continue
		}
		setParts = append(setParts, c+"=excluded."+c)
	}
	q := "INSERT INTO items (" + strings.Join(model.Columns, ",") + ") VALUES (" + placeholders +
		") ON CONFLICT(token) DO UPDATE SET " + strings.Join(setParts, ", ")
	stmt, err := tx.Prepare(q)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range list {
		if strings.TrimSpace(list[i].Engine) == "" {
			list[i].Engine = identity.EngineFor(list[i].Source, list[i].Extra)
		}
		if strings.TrimSpace(list[i].Origin) == "" {
			list[i].Origin = identity.OriginFor(list[i].Engine)
		}
		if _, err := stmt.Exec(list[i].Values()...); err != nil {
			return fmt.Errorf("写入 %s: %w", list[i].Token, err)
		}
		uid := model.MediaUID(list[i].Source, list[i].SourceID, list[i].Token)
		if _, err := tx.Exec("UPDATE items SET uid = ? WHERE token = ? AND COALESCE(uid,'') = ''", uid, list[i].Token); err != nil {
			return err
		}
	}
	return nil
}

// ApplyInboxBatch commits item upserts and inbox status updates atomically.
// This keeps an item from being written while its inbox row remains pending.
func (s *Store) ApplyInboxBatch(rows []model.Row, statuses map[int64]string) error {
	if len(rows) == 0 && len(statuses) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := upsertRowsTx(tx, rows); err != nil {
		return err
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	for id, status := range statuses {
		if _, err := tx.Exec(`UPDATE inbox_items SET status=?, updated_at=? WHERE id=?`, status, now, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetRow 按 token 精确读取。
func (s *Store) GetRow(token string) (model.Row, bool, error) {
	token = s.ResolveToken(token)
	var r model.Row
	q := "SELECT " + s.cols + ", COALESCE(uid,'') FROM items WHERE token = ?"
	dest := append(r.Ptrs(), &r.UID)
	err := s.db.QueryRow(q, token).Scan(dest...)
	if err == sql.ErrNoRows {
		return r, false, nil
	}
	return r, err == nil, err
}

// ---------- 单字段更新 ----------

func (s *Store) execForTokens(q string, tokens []string, args ...any) error {
	tokens = s.ResolveTokens(tokens)
	if len(tokens) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(q)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, t := range tokens {
		a := append(append([]any{}, args...), t)
		if _, err := stmt.Exec(a...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetFav 收藏/取消收藏。
func (s *Store) SetFav(tokens []string, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	return s.execForTokens("UPDATE items SET fav = ? WHERE token = ?", tokens, v)
}

// SetRating 打分（0 表示清除）。
func (s *Store) SetRating(tokens []string, value int) error {
	return s.execForTokens("UPDATE items SET rating = ? WHERE token = ?", tokens, fmt.Sprint(value))
}

// SetStatus 直接改状态（mark/已看/待看）。
func (s *Store) SetStatus(tokens []string, status string) error {
	q := "UPDATE items SET status = ? WHERE token = ?"
	if status == "watched" {
		q = "UPDATE items SET last_play = ? WHERE token = ?"
		return s.execForTokens(q, tokens, time.Now().Format("2006-01-02 15:04:05"))
	}
	return s.execForTokens(q, tokens, status)
}

// SetWatched 标记已看/未看（未看清空 last_play，与旧版一致）。
func (s *Store) SetWatched(tokens []string, on bool) error {
	if on {
		return s.execForTokens("UPDATE items SET last_play = ? WHERE token = ?", tokens,
			time.Now().Format("2006-01-02 15:04:05"))
	}
	return s.execForTokens("UPDATE items SET last_play = '' WHERE token = ?", tokens)
}

// Trash 移入回收站：记录原状态，恢复时回滚。
func (s *Store) Trash(tokens []string) error {
	tokens = s.ResolveTokens(tokens)
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tokens {
		if _, err := tx.Exec(
			"UPDATE items SET recycled_from = CASE WHEN status = 'recycled' THEN recycled_from ELSE status END, "+
				"status = 'recycled', recycled_at = ? WHERE token = ?", now, t); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Restore 从回收站恢复：回到原状态（缺省 new）。
func (s *Store) Restore(tokens []string) error {
	tokens = s.ResolveTokens(tokens)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tokens {
		if _, err := tx.Exec(
			"UPDATE items SET status = CASE WHEN recycled_from = '' THEN 'new' ELSE recycled_from END, "+
				"recycled_at = '', recycled_from = '' WHERE token = ?", t); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RemovePermanently 彻底删除台账行（文件删除由调用方负责）。
func (s *Store) RemovePermanently(tokens []string, deleted []model.DeletedToken) error {
	tokens = s.ResolveTokens(tokens)
	// 事务内不能再查 alias 表（单连接会死锁）；先在事务外解析。
	for i := range deleted {
		deleted[i].Token = s.ResolveToken(deleted[i].Token)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	uidByToken := make(map[string]string, len(tokens))
	for _, t := range tokens {
		var uid string
		_ = tx.QueryRow("SELECT COALESCE(uid,'') FROM items WHERE token = ?", t).Scan(&uid)
		if uid != "" {
			uidByToken[t] = uid
		}
	}
	for _, t := range tokens {
		if _, err := tx.Exec("DELETE FROM items WHERE token = ?", t); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM collection_items WHERE token = ? OR (item_uid <> '' AND item_uid = ?)", t, uidByToken[t]); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM item_tags WHERE token = ? OR (item_uid <> '' AND item_uid = ?)", t, uidByToken[t]); err != nil {
			return err
		}
	}
	for _, d := range deleted {
		uid := strings.TrimSpace(d.UID)
		if uid == "" {
			uid = uidByToken[d.Token]
		}
		if _, err := tx.Exec(
			"INSERT INTO deleted_tokens (token, source, title, deleted_at, uid) VALUES (?,?,?,?,?) "+
				"ON CONFLICT(token) DO UPDATE SET source=excluded.source, title=excluded.title, deleted_at=excluded.deleted_at, uid=excluded.uid",
			d.Token, d.Source, d.Title, d.DeletedAt, uid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- 彻底删除记录 ----------

// LoadDeleted 合并 deleted.json 和 deleted_tokens 表。
func (s *Store) LoadDeleted(dataDir string) map[string]model.DeletedToken {
	out := map[string]model.DeletedToken{}
	if b, err := os.ReadFile(filepath.Join(dataDir, "deleted.json")); err == nil {
		var list []model.DeletedToken
		if jsonx.Unmarshal(b, &list) == nil {
			for _, d := range list {
				if d.Token != "" {
					out[strings.ToLower(d.Token)] = d
				}
				if d.UID != "" {
					out[strings.ToLower(d.UID)] = d
				}
			}
		}
	}
	rows, err := s.db.Query("SELECT COALESCE(token,''), COALESCE(source,''), COALESCE(title,''), COALESCE(deleted_at,''), COALESCE(uid,'') FROM deleted_tokens")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var d model.DeletedToken
			if rows.Scan(&d.Token, &d.Source, &d.Title, &d.DeletedAt, &d.UID) == nil && d.Token != "" {
				out[strings.ToLower(d.Token)] = d
				if d.UID != "" {
					out[strings.ToLower(d.UID)] = d
				}
			}
		}
	}
	return out
}

// SaveDeletedJSON 把内存里的删除记录写回 deleted.json（原版格式：数组）。
func SaveDeletedJSON(dataDir string, m map[string]model.DeletedToken) error {
	list := make([]model.DeletedToken, 0, len(m))
	// m 同时按 token/uid 建键，写文件前按记录去重。
	seen := make(map[string]bool, len(m))
	for _, d := range m {
		key := d.Token
		if key == "" {
			key = d.UID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		list = append(list, d)
	}
	b, _ := json.MarshalIndent(list, "", "  ")
	return os.WriteFile(filepath.Join(dataDir, "deleted.json"), b, 0o644)
}

// ---------- 合集 ----------

// Collections 返回全部合集（带有效条目数和最近使用时间）。
func (s *Store) Collections() ([]model.Collection, error) {
	rows, err := s.db.Query(`
		SELECT c.id, COALESCE(c.name,''), COALESCE(c.color,''),
		       COALESCE(NULLIF(c.cover_token,''), (SELECT COALESCE(NULLIF((SELECT token FROM items WHERE uid = ci.item_uid), ''), ci.token) FROM collection_items ci WHERE ci.collection_id = c.id ORDER BY ci.added_at ASC, ci.rowid ASC LIMIT 1), ''),
		       (SELECT COUNT(DISTINCT i.token) FROM collection_items ci
			JOIN items i ON i.uid = ci.item_uid OR i.token = ci.token
			WHERE ci.collection_id = c.id AND i.status <> 'recycled'),
		       COALESCE(c.created_at,''), COALESCE(c.updated_at,''),
		       COALESCE((SELECT MAX(ci.added_at) FROM collection_items ci WHERE ci.collection_id = c.id), '')
		FROM collections c ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Collection
	for rows.Next() {
		var c model.Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.CoverToken, &c.Count, &c.CreatedAt, &c.UpdatedAt, &c.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CollectionsForToken 返回某条目所属的合集 id 集合。
func (s *Store) CollectionsForToken(token string) (map[int64]bool, error) {
	token = s.ResolveToken(token)
	rows, err := s.db.Query("SELECT collection_id FROM collection_items WHERE token = ? OR item_uid = (SELECT uid FROM items WHERE token = ?)", token, token)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// CollectionTokens 返回合集内 token（按加入时间倒序）。
func (s *Store) CollectionTokens(id int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT COALESCE(NULLIF((SELECT token FROM items WHERE uid = ci.item_uid), ''), ci.token)
		FROM collection_items ci WHERE ci.collection_id = ? ORDER BY ci.added_at DESC, ci.rowid DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

// CreateCollection 新建合集，返回 id。
func (s *Store) CreateCollection(name, color string) (int64, error) {
	now := time.Now().Format("2006-01-02 15:04:05")
	res, err := s.db.Exec(
		"INSERT INTO collections (name, color, created_at, updated_at) VALUES (?,?,?,?)",
		strings.TrimSpace(name), color, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EnsureCollection 按名称取回已有合集，不存在时创建，并把 tokens 加入合集。
// 名称比较不区分大小写和首尾空格。
func (s *Store) EnsureCollection(name, color string, tokens []string) (int64, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, false, fmt.Errorf("合集名不能为空")
	}
	tokens = s.ResolveTokens(tokens)
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()

	var id int64
	existing := false
	if err := tx.QueryRow("SELECT id FROM collections WHERE name = ? COLLATE NOCASE LIMIT 1", name).Scan(&id); err == nil {
		existing = true
	} else if err != sql.ErrNoRows {
		return 0, false, err
	}
	if !existing {
		res, err := tx.Exec("INSERT INTO collections (name, color, created_at, updated_at) VALUES (?,?,?,?)",
			name, color, now, now)
		if err != nil {
			if lookupErr := tx.QueryRow("SELECT id FROM collections WHERE name = ? COLLATE NOCASE LIMIT 1", name).Scan(&id); lookupErr != nil {
				return 0, false, err
			}
			existing = true
		} else if id, err = res.LastInsertId(); err != nil {
			return 0, false, err
		}
	}
	for _, token := range tokens {
		if _, err := tx.Exec(
			"INSERT INTO collection_items (collection_id, token, item_uid, added_at) "+
				"VALUES (?,?,COALESCE((SELECT uid FROM items WHERE token = ?),''),?) "+
				"ON CONFLICT DO NOTHING", id, token, token, now); err != nil {
			return 0, false, err
		}
	}
	if _, err := tx.Exec("UPDATE collections SET updated_at = ? WHERE id = ?", now, id); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return id, existing, nil
}

// SetCollectionCover 设置合集封面 token；空值恢复默认（第一条）。
func (s *Store) SetCollectionCover(id int64, token string) error {
	token = s.ResolveToken(token)
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.db.Exec("UPDATE collections SET cover_token = ?, updated_at = ? WHERE id = ?", strings.TrimSpace(token), now, id)
	return err
}

// UpdateCollection 改名/改色/无操作。
func (s *Store) UpdateCollection(id int64, name, color string) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	if name != "" {
		if _, err := s.db.Exec("UPDATE collections SET name = ?, updated_at = ? WHERE id = ?", name, now, id); err != nil {
			return err
		}
	}
	if color != "" {
		if _, err := s.db.Exec("UPDATE collections SET color = ?, updated_at = ? WHERE id = ?", color, now, id); err != nil {
			return err
		}
	}
	return nil
}

// DeleteCollection 删除合集及其关联。
func (s *Store) DeleteCollection(id int64) error {
	if _, err := s.db.Exec("DELETE FROM collection_items WHERE collection_id = ?", id); err != nil {
		return err
	}
	_, err := s.db.Exec("DELETE FROM collections WHERE id = ?", id)
	return err
}

// AddToCollection 把条目加入合集（幂等）。
func (s *Store) AddToCollection(id int64, tokens []string) error {
	tokens = s.ResolveTokens(tokens)
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tokens {
		if _, err := tx.Exec(
			"INSERT INTO collection_items (collection_id, token, item_uid, added_at) "+
				"VALUES (?,?,COALESCE((SELECT uid FROM items WHERE token = ?),''),?) "+
				"ON CONFLICT DO NOTHING", id, t, t, now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("UPDATE collections SET updated_at = ? WHERE id = ?", now, id); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveFromCollection 移出合集。
func (s *Store) RemoveFromCollection(id int64, tokens []string) error {
	tokens = s.ResolveTokens(tokens)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tokens {
		if _, err := tx.Exec("DELETE FROM collection_items WHERE collection_id = ? AND (token = ? OR item_uid = (SELECT uid FROM items WHERE token = ?))", id, t, t); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("UPDATE collections SET updated_at = ? WHERE id = ?", time.Now().Format("2006-01-02 15:04:05"), id); err != nil {
		return err
	}
	return tx.Commit()
}

// Audit 写一条审计记录（失败不影响主流程）。
func (s *Store) Audit(action, token, detail string) {
	_, _ = s.db.Exec("INSERT INTO audit_log (at, action, token, detail) VALUES (?,?,?,?)",
		time.Now().Format("2006-01-02 15:04:05"), action, token, detail)
}
