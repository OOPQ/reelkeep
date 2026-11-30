package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateLegacyLinkCandidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE link_candidates (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		batch_id TEXT DEFAULT '', url TEXT NOT NULL UNIQUE, source TEXT DEFAULT '',
		title TEXT DEFAULT '', page_url TEXT DEFAULT '', media_url TEXT DEFAULT '',
		token TEXT DEFAULT '', uid TEXT DEFAULT '', size INTEGER DEFAULT 0,
		content_type TEXT DEFAULT '', mode TEXT DEFAULT '', online INTEGER DEFAULT 0,
		range_ok INTEGER DEFAULT 0, probe_error TEXT DEFAULT '', error TEXT DEFAULT '',
		status TEXT DEFAULT 'pending', created_at TEXT DEFAULT '', updated_at TEXT DEFAULT ''
	)`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO link_candidates(url,source,title,token,status)
		VALUES('https://example.com/a','demo','A','demo@a','pending')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	items, _, err := st.ListInboxItems(InboxFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Token != "demo@a" || items[0].Kind != "link" {
		t.Fatalf("items = %+v", items)
	}
	var n int
	_ = st.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='link_candidates'`).Scan(&n)
	if n != 0 {
		t.Fatal("legacy link_candidates table should be removed")
	}
}
