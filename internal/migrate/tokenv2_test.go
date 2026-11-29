package migrate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func TestTokenV2MigrationKeepsUIDAndRelations(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	rows := []model.Row{
		{
			Token: "ytdlp@abc123", Source: "ytdlp", SourceID: "abc123",
			Title: "YouTube Demo", URL: "https://cdn/v.mp4", PageURL: "https://www.youtube.com/watch?v=abc123",
			Extra:    `{"extractor":"Youtube","extractorKey":"Youtube"}`,
			FileName: "abc123.mp4", FilePath: `C:\media\abc123.mp4`, FileSize: "10",
		},
		{
			Token: "12345", Source: "pektino", SourceID: "12345",
			Title: "Pektino Demo", URL: "https://cdn/p.mp4", PageURL: "https://pektino.com/video/12345",
		},
		{
			Token: "web@deadbeef", Source: "web", SourceID: "deadbeef",
			Title: "Web Demo", URL: "https://cdn/w.mp4", PageURL: "https://example.com/w",
		},
	}
	if err := st.UpsertRows(rows); err != nil {
		t.Fatal(err)
	}
	before, ok, err := st.GetRow("ytdlp@abc123")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	var uidBefore string
	if err := st.DB().QueryRow("SELECT uid FROM items WHERE token=?", before.Token).Scan(&uidBefore); err != nil {
		t.Fatal(err)
	}

	cid, err := st.CreateCollection("合集", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddToCollection(cid, []string{"ytdlp@abc123"}); err != nil {
		t.Fatal(err)
	}
	tid, err := st.CreateTag("标签", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddToTag(tid, []string{"ytdlp@abc123"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveTask(model.DownloadTask{Token: "ytdlp@abc123", Source: "ytdlp", SourceID: "abc123", URL: "https://www.youtube.com/watch?v=abc123", Mode: "ytdlp", State: "queued"}); err != nil {
		t.Fatal(err)
	}

	plan, err := BuildPlan(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", plan.Conflicts)
	}
	res, err := Apply(context.Background(), st, plan)
	if err != nil {
		t.Fatal(err)
	}
	if res.Migrated == 0 {
		t.Fatal("expected migrations")
	}

	// 按 token 命名的封面/缩略图/快照也要跟着迁移。
	covers := t.TempDir()
	thumbs := t.TempDir()
	snaps := t.TempDir()
	for _, dir := range []string{covers, thumbs} {
		if err := os.WriteFile(filepath.Join(dir, "ytdlp@abc123.jpg"), []byte("img"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(snaps, "ytdlp@abc123_1.jpg"), []byte("snap"), 0o644); err != nil {
		t.Fatal(err)
	}
	renamed, pairs, ferrs := RenameTokenFiles(plan, []string{covers, thumbs}, snaps)
	if len(ferrs) != 0 || renamed != 3 || len(pairs) != 3 {
		t.Fatalf("renamed=%d pairs=%d errs=%v", renamed, len(pairs), ferrs)
	}
	for _, dir := range []string{covers, thumbs} {
		if _, err := os.Stat(filepath.Join(dir, "youtube@abc123.jpg")); err != nil {
			t.Fatalf("cover not renamed in %s: %v", dir, err)
		}
	}
	if _, err := os.Stat(filepath.Join(snaps, "youtube@abc123_1.jpg")); err != nil {
		t.Fatalf("snapshot not renamed: %v", err)
	}
	restored, rerrs := RollbackFileRenames(pairs)
	if len(rerrs) != 0 || restored != 3 {
		t.Fatalf("restored=%d errs=%v", restored, rerrs)
	}
	if _, err := os.Stat(filepath.Join(covers, "ytdlp@abc123.jpg")); err != nil {
		t.Fatalf("rollback cover failed: %v", err)
	}

	// 旧 token 仍可解析；旧行已变成 provider@nativeID。
	row, ok, err := st.GetRow("ytdlp@abc123")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if row.Token != "youtube@abc123" || row.Source != "youtube" || row.SourceID != "abc123" {
		t.Fatalf("migrated row = %+v", row)
	}
	var uidAfter string
	if err := st.DB().QueryRow("SELECT uid FROM items WHERE token=?", row.Token).Scan(&uidAfter); err != nil {
		t.Fatal(err)
	}
	if uidBefore == "" || uidAfter != uidBefore {
		t.Fatalf("uid changed: %q -> %q", uidBefore, uidAfter)
	}
	if got := st.ResolveToken("ytdlp@abc123"); got != "youtube@abc123" {
		t.Fatalf("resolve = %q", got)
	}

	tokens, err := st.CollectionTokens(cid)
	if err != nil || len(tokens) != 1 || tokens[0] != "youtube@abc123" {
		t.Fatalf("collection tokens = %v, err=%v", tokens, err)
	}
	tagTokens, err := st.TagTokens(tid)
	if err != nil || len(tagTokens) != 1 || tagTokens[0] != "youtube@abc123" {
		t.Fatalf("tag tokens = %v, err=%v", tagTokens, err)
	}
	tasks, err := st.LoadTasks()
	if err != nil || len(tasks) != 1 || tasks[0].Token != "youtube@abc123" ||
		tasks[0].Source != "youtube" || tasks[0].SourceID != "abc123" {
		t.Fatalf("tasks = %+v, err=%v", tasks, err)
	}

	// 裸 token 也应该变成 source@id。
	p, ok, err := st.GetRow("pektino@12345")
	if err != nil || !ok || p.Token != "pektino@12345" {
		t.Fatalf("pektino row = %+v, err=%v", p, err)
	}
	if got := st.ResolveToken("12345"); got != "pektino@12345" {
		t.Fatalf("legacy bare resolve = %q", got)
	}

	// web token 已经是规范格式，不应被改成 host@...
	if got := st.ResolveToken("web@deadbeef"); got != "web@deadbeef" {
		t.Fatalf("web token changed: %q", got)
	}

	ledgerPath := filepath.Join(t.TempDir(), "ledger.csv")
	n, err := WriteLedger(ledgerPath, st)
	if err != nil || n != len(rows) {
		t.Fatalf("ledger rows=%d err=%v", n, err)
	}
	b, err := os.ReadFile(ledgerPath)
	if err != nil || !strings.Contains(string(b), "uid") {
		t.Fatalf("ledger header missing uid: %v", err)
	}
}

func TestDeletedTokenMigration(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	row := model.Row{Token: "ytdlp@dead", Source: "ytdlp", SourceID: "dead", Title: "Gone", URL: "https://x/v.mp4"}
	if err := st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	if err := st.RemovePermanently([]string{"ytdlp@dead"}, []model.DeletedToken{{Token: "ytdlp@dead", Source: "ytdlp", Title: "Gone"}}); err != nil {
		t.Fatal(err)
	}
	plan, err := BuildPlan(st)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), st, plan); err != nil {
		t.Fatal(err)
	}
	if got := st.ResolveToken("ytdlp@dead"); got != "web@dead" {
		t.Fatalf("deleted alias = %q", got)
	}
	var token string
	if err := st.DB().QueryRow("SELECT token FROM deleted_tokens LIMIT 1").Scan(&token); err != nil {
		t.Fatal(err)
	}
	if token != "web@dead" {
		t.Fatalf("deleted token = %q", token)
	}
}
