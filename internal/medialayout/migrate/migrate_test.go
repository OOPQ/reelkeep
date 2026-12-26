package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestService(t *testing.T) (*Service, *store.Store, config.Paths) {
	t.Helper()
	paths := config.ForRoot(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(paths.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := New(Options{
		ContentDir: paths.Content,
		DataDir:    paths.DataDir,
		Store:      st,
		Rows: func() []model.Row {
			got, err := st.LoadRows()
			if err != nil {
				return nil
			}
			return got
		},
		Log:    func(string, string) {},
		Reload: func() {},
	})
	return svc, st, paths
}

func TestPlanRunAndRollback(t *testing.T) {
	svc, st, paths := newTestService(t)
	oldPath := filepath.Join(paths.Content, "pektino", "aaaa.mp4")
	writeFile(t, oldPath, "row-video")
	if err := st.UpsertRows([]model.Row{{
		Token: "pektino@aaaa", Source: "pektino", SourceID: "aaaa", Title: "P", Status: "done",
		FileName: "aaaa.mp4", FilePath: oldPath, FileSize: "9",
	}}); err != nil {
		t.Fatal(err)
	}

	plan := svc.BuildPlan()
	if plan.ToMove != 1 || len(plan.Items) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	want := filepath.Join(paths.Content, "pektino@aaaa.mp4")
	if plan.Items[0].NewPath != want {
		t.Fatalf("target = %q", plan.Items[0].NewPath)
	}
	j := JournalFromPlan(plan, "backup.db")
	if n := svc.Run(j, false); n != 1 || j.State != "completed" {
		t.Fatalf("run touched=%d state=%q", n, j.State)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("flat file missing: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("old file should be moved")
	}
	got, ok, _ := st.GetRow("pektino@aaaa")
	if !ok || got.FilePath != want || got.FileName != "pektino@aaaa.mp4" {
		t.Fatalf("row not updated: %+v", got)
	}

	restored, skipped := svc.Rollback(j)
	if restored != 1 || skipped != 0 || j.State != "rolled_back" {
		t.Fatalf("rollback restored=%d skipped=%d state=%q", restored, skipped, j.State)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("rolled back file missing: %v", err)
	}
	got, _, _ = st.GetRow("pektino@aaaa")
	if got.FilePath != oldPath {
		t.Fatalf("row not rolled back: %+v", got)
	}
}

func TestPlanRenamesOnConflict(t *testing.T) {
	svc, st, paths := newTestService(t)
	oldPath := filepath.Join(paths.Content, "pektino", "aaaa.mp4")
	writeFile(t, oldPath, "row-video")
	existing := filepath.Join(paths.Content, "pektino@aaaa.mp4")
	writeFile(t, existing, "other-video")
	if err := st.UpsertRows([]model.Row{{
		Token: "pektino@aaaa", Source: "pektino", SourceID: "aaaa", Status: "done",
		FileName: "aaaa.mp4", FilePath: oldPath, FileSize: "9",
	}}); err != nil {
		t.Fatal(err)
	}

	plan := svc.BuildPlan()
	if plan.ToMove != 1 || plan.Renamed != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	got := plan.Items[0].NewPath
	if got == existing || !strings.HasPrefix(filepath.Base(got), "pektino@aaaa~") {
		t.Fatalf("conflict target = %q", got)
	}
	if b, err := os.ReadFile(existing); err != nil || string(b) != "other-video" {
		t.Fatalf("existing target was overwritten: %q %v", b, err)
	}
}

func TestRunResumesMovedJournal(t *testing.T) {
	svc, st, paths := newTestService(t)
	oldPath := filepath.Join(paths.Content, "pektino", "aaaa.mp4")
	newPath := filepath.Join(paths.Content, "pektino@aaaa.mp4")
	if err := st.UpsertRows([]model.Row{{
		Token: "pektino@aaaa", Source: "pektino", SourceID: "aaaa", Status: "done",
		FileName: "aaaa.mp4", FilePath: oldPath, FileSize: "9",
	}}); err != nil {
		t.Fatal(err)
	}
	// 模拟：文件已改名、日志写了 moved，但进程在写台账前退出。
	writeFile(t, newPath, "row-video")
	j := &Journal{
		Version: 1, ID: "layout-crash", State: "running", StartedAt: "2026-01-01 00:00:00",
		Items: []Item{{Token: "pektino@aaaa", Source: "pektino", OldPath: oldPath, NewPath: newPath, Size: 9, Mtime: "2026-01-01 00:00:00", State: "moved"}},
	}
	if err := svc.SaveJournal(j); err != nil {
		t.Fatal(err)
	}
	if n := svc.Run(j, false); n != 1 || j.State != "completed" {
		t.Fatalf("resume touched=%d state=%q", n, j.State)
	}
	got, ok, _ := st.GetRow("pektino@aaaa")
	if !ok || got.FilePath != newPath {
		t.Fatalf("resume did not commit row: %+v", got)
	}
	saved, err := svc.LoadJournal()
	if err != nil || saved.State != "completed" {
		t.Fatalf("journal = %+v %v", saved, err)
	}
}

func TestRelinkUsesUIDAndConsumesNothingItself(t *testing.T) {
	svc, st, paths := newTestService(t)
	flat := filepath.Join(paths.Content, "youtube@uid-yt1.mp4")
	writeFile(t, flat, "flat-video")
	if err := st.UpsertRows([]model.Row{{
		Token: "youtube@yt1", UID: "uid-yt1", Source: "youtube", SourceID: "yt1", Title: "Y", Status: "done",
		FileName: "uid-yt1.mp4", FilePath: filepath.Join(paths.Content, "ytdlp", "youtube", "uid-yt1.mp4"), FileSize: "10",
	}}); err != nil {
		t.Fatal(err)
	}
	// 不存在的旧路径 + 对照表 → 重新指向实际文件。
	rows2, err := st.LoadRows()
	if err != nil {
		t.Fatal(err)
	}
	dirty, n := Relink([]backup.MediaLocation{{UID: "uid-yt1", Token: "youtube@yt1", Path: flat}}, rows2)
	if n != 1 || len(dirty) != 1 {
		t.Fatalf("relinked %d dirty=%d", n, len(dirty))
	}
	if dirty[0].FilePath != flat || dirty[0].FileName != "youtube@uid-yt1.mp4" {
		t.Fatalf("row = %+v", dirty[0])
	}
	if dirty[0].Title != "Y" || dirty[0].Status != "done" {
		t.Fatalf("business fields must survive relink: %+v", dirty[0])
	}
	_ = svc
}
