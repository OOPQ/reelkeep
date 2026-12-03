package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func openMigrationDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestFreshDatabaseRecordsSchemaVersion(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var version int
	if err := st.DB().QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != CurrentSchemaVersion() {
		t.Fatalf("schema version = %d, want %d", version, CurrentSchemaVersion())
	}
	for _, table := range []string{"schema_migrations", "items", "media_jobs", "cover_assets", "preview_assets"} {
		var n int
		if err := st.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("table %s missing", table)
		}
	}
	// v2 必须在新建库上也补出画质列。
	var quality int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM pragma_table_info('download_tasks') WHERE name='quality'`).Scan(&quality); err != nil {
		t.Fatal(err)
	}
	if quality != 1 {
		t.Fatal("download_tasks.quality 未创建")
	}
	var autoMode int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM pragma_table_info('rank_charts') WHERE name='auto_mode'`).Scan(&autoMode); err != nil {
		t.Fatal(err)
	}
	if autoMode != 1 {
		t.Fatal("rank_charts.auto_mode 未创建")
	}
}

func TestReopenDoesNotReplayMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var rows, version int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if err := st.DB().QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if rows != len(migrations) || version != CurrentSchemaVersion() {
		t.Fatalf("重开后迁移记录 = %d 条 / v%d", rows, version)
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	db := openMigrationDB(t)
	list := []migration{
		{version: 1, name: "one", fn: func(q queryer) error {
			_, err := q.Exec(`CREATE TABLE migration_one (id INTEGER)`)
			return err
		}},
		{version: 2, name: "broken", fn: func(q queryer) error {
			if _, err := q.Exec(`CREATE TABLE migration_two (id INTEGER)`); err != nil {
				return err
			}
			_, err := q.Exec(`INSERT INTO table_that_does_not_exist(id) VALUES(1)`)
			return err
		}},
		{version: 3, name: "three", fn: func(q queryer) error { return nil }},
	}
	if err := applyMigrations(db, list); err == nil {
		t.Fatal("坏迁移应返回错误")
	}

	var two, version int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='migration_two'`).Scan(&two); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if two != 0 {
		t.Fatal("失败迁移里的建表应回滚")
	}
	if version != 1 {
		t.Fatalf("只应记录 v1，实际 v%d", version)
	}
}

func TestNewerSchemaRefusesOldBinary(t *testing.T) {
	db := openMigrationDB(t)
	one := []migration{{version: 1, name: "one", fn: func(q queryer) error { return nil }}}
	if err := applyMigrations(db, one); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations(version, name, applied_at) VALUES(2, 'future', '')`); err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(db, one); err == nil {
		t.Fatal("旧程序打开更高版本 schema 应拒绝")
	}
}

func TestLegacyDatabaseAddsColumnsWithoutLosingRows(t *testing.T) {
	db := openMigrationDB(t)
	for _, stmt := range []string{
		`CREATE TABLE items (
			token TEXT PRIMARY KEY, status TEXT DEFAULT '', fav TEXT DEFAULT '',
			rank TEXT DEFAULT '', page TEXT DEFAULT '', duration TEXT DEFAULT '',
			seconds TEXT DEFAULT '', res TEXT DEFAULT '', views TEXT DEFAULT '',
			likes TEXT DEFAULT '', uploaded TEXT DEFAULT '', url TEXT DEFAULT '',
			page_url TEXT DEFAULT '', site TEXT DEFAULT '', source TEXT DEFAULT '',
			source_id TEXT DEFAULT '', title TEXT DEFAULT '', cover_url TEXT DEFAULT '',
			download_kind TEXT DEFAULT '', download_headers TEXT DEFAULT '', extra TEXT DEFAULT '',
			first_seen TEXT DEFAULT '', last_seen TEXT DEFAULT '', sent_at TEXT DEFAULT '',
			note TEXT DEFAULT '', file_name TEXT DEFAULT '', file_path TEXT DEFAULT '',
			file_size TEXT DEFAULT '', file_date TEXT DEFAULT '', play_count TEXT DEFAULT '',
			last_play TEXT DEFAULT '', rating TEXT DEFAULT '', recycled_at TEXT DEFAULT '',
			recycled_from TEXT DEFAULT ''
		)`,
		`CREATE TABLE collections (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL,
			created_at TEXT DEFAULT '', updated_at TEXT DEFAULT ''
		)`,
		`CREATE TABLE download_tasks (
			token TEXT PRIMARY KEY, url TEXT DEFAULT '', state TEXT DEFAULT '',
			added_at TEXT DEFAULT '', started_at TEXT DEFAULT '', finished_at TEXT DEFAULT ''
		)`,
		`CREATE TABLE deleted_tokens (
			token TEXT PRIMARY KEY, source TEXT DEFAULT '', title TEXT DEFAULT '', deleted_at TEXT DEFAULT ''
		)`,
		`INSERT INTO items(token, status, title) VALUES('legacy', 'done', '旧条目')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	if err := applyMigrations(db, migrations); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ table, column string }{
		{"items", "uid"}, {"items", "file_added_at"}, {"items", "engine"}, {"items", "origin"},
		{"collections", "color"}, {"collections", "cover_token"},
		{"download_tasks", "files"}, {"download_tasks", "name"}, {"download_tasks", "quality"},
		{"deleted_tokens", "uid"},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, c.table, c.column).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("%s.%s 未补齐", c.table, c.column)
		}
	}
	var title string
	if err := db.QueryRow(`SELECT title FROM items WHERE token='legacy'`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "旧条目" {
		t.Fatalf("旧数据丢失: %q", title)
	}
}
