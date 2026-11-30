package store

import (
	"path/filepath"
	"testing"
)

func TestTokenLifecycle(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.db.Exec(`INSERT INTO items(token,uid,status,title) VALUES
		('recycled-token','uid-rec','recycled','Recycled'),
		('active-token','uid-active','new','Active')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO deleted_tokens(token,source,title,deleted_at,uid)
		VALUES('deleted-token','demo','Deleted','2026-11-30 00:00:00','uid-del')`); err != nil {
		t.Fatal(err)
	}
	statuses, err := st.TokenLifecycle(
		[]string{"recycled-token", "active-token", "deleted-token", "missing-token", "uid-alias-token"},
		[]string{"uid-rec", "uid-active", "uid-del", "", "uid-del"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if statuses["recycled-token"] != "recycled" || statuses["uid-alias-token"] != "deleted" {
		t.Fatalf("statuses = %+v", statuses)
	}
	if statuses["deleted-token"] != "deleted" || statuses["active-token"] != "" {
		t.Fatalf("statuses = %+v", statuses)
	}
}
