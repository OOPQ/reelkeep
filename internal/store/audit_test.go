package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestMaintenanceAuditDataChain(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertRows([]model.Row{
		{Token: "pending-with-item", UID: "u1", Source: "x", SourceID: "one", Status: "new"},
		{Token: "added-no-file", UID: "u2", Source: "x", SourceID: "two", Status: "new"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertInboxItems([]model.InboxItem{
		{Kind: "chart", URL: "https://example.com/1", Token: "pending-with-item", Status: "pending"},
	}); err != nil {
		t.Fatal(err)
	}
	report, err := st.MaintenanceAudit()
	if err != nil {
		t.Fatal(err)
	}
	issues := map[string]int{}
	for _, issue := range report.Issues {
		issues[issue.Key] = issue.Count
	}
	if issues["pending_inbox_has_item"] == 0 {
		t.Fatalf("pending_inbox_has_item not detected: %+v", issues)
	}
	if issues["added_item_without_download"] == 0 {
		t.Fatalf("added_item_without_download not detected: %+v", issues)
	}
}

func TestMaintenanceAuditFindsOrphans(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertRows([]model.Row{
		{Token: "done-missing", UID: "u1", Source: "x", SourceID: "one", Status: "done", Title: "Done"},
		{Token: "other", UID: "u2", Source: "x", SourceID: "two", Status: "new", Title: "Other"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertInboxItems([]model.InboxItem{
		{
			Kind: "link", URL: "https://example.com/missing", Token: "inbox-missing",
			Status: "added", Title: "Missing",
		},
		{
			Kind: "link", URL: "https://example.com/pending", Token: "inbox-pending",
			Status: "pending", Title: "Pending",
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE inbox_items SET updated_at=? WHERE token='inbox-pending'`,
		time.Now().AddDate(0, 0, -31).Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO item_tags(tag_id, token, item_uid, added_at) VALUES(1,'missing-token','','')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO collection_items(collection_id, token, item_uid, added_at) VALUES(1,'missing-token','','')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO rank_entries(snapshot_id,rank,token,uid,title,page_url,cover_url,score,extra)
		VALUES(999,1,'orphan-rank','','','','',0,'')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO cover_tasks(token,url,status,attempts,next_at,last_error,created_at,updated_at)
		VALUES('orphan-cover','','pending',0,'','','','')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO download_tasks(token,item_uid,state,started_at) VALUES('ghost-download','','done','')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO download_tasks(token,item_uid,state,started_at) VALUES('stale-download','','downloading',?)`,
		time.Now().Add(-24*time.Hour).Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	report, err := st.MaintenanceAudit()
	if err != nil {
		t.Fatal(err)
	}
	issues := map[string]int{}
	for _, issue := range report.Issues {
		issues[issue.Key] = issue.Count
	}
	for _, key := range []string{
		"done_item_without_file",
		"added_inbox_missing_item",
		"stale_pending_inbox",
		"done_download_missing_item",
		"stale_downloading_task",
		"orphan_item_tag",
		"orphan_collection_item",
		"orphan_rank_entry",
		"orphan_cover_task",
	} {
		if issues[key] == 0 {
			t.Fatalf("%s not detected: %+v", key, issues)
		}
	}
}
