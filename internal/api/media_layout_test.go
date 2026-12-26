package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/model"
)

func writeMediaFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMediaLayoutMigrationAndRollback(t *testing.T) {
	s, ts := newP3Server(t)
	oldPektino := filepath.Join(s.paths.Content, "pektino", "aaaa.mp4")
	writeMediaFile(t, oldPektino, "pektino-video")
	ytUID := model.MediaUID("youtube", "yt1", "youtube@yt1")
	oldYoutube := filepath.Join(s.paths.Content, "ytdlp", "youtube", ytUID+".mp4")
	writeMediaFile(t, oldYoutube, "youtube-video")
	// 未登记文件不参与迁移。
	unknown := filepath.Join(s.paths.Content, "pektino", "unknown.mp4")
	writeMediaFile(t, unknown, "unknown")

	rows := []model.Row{
		{Token: "pektino@aaaa", Source: "pektino", SourceID: "aaaa", Title: "P", Status: "done", Fav: "1", Rating: "5",
			FileName: "aaaa.mp4", FilePath: oldPektino, FileSize: "13", FileDate: "2026-01-01 00:00:00", FileAddedAt: "2026-01-02 00:00:00", Note: "auto:download"},
		{Token: "youtube@yt1", Source: "youtube", SourceID: "yt1", Engine: "ytdlp", Title: "Y", Status: "done",
			FileName: ytUID + ".mp4", FilePath: oldYoutube, FileSize: "14", FileDate: "2026-01-01 00:00:00", FileAddedAt: "2026-01-02 00:00:00"},
	}
	if err := s.st.UpsertRows(rows); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	if _, err := s.Scan(false); err != nil {
		t.Fatal(err)
	}

	out := getJSON(t, ts, "/api/maintenance/layout")
	layout := out["layout"].(map[string]any)
	plan := layout["plan"].(map[string]any)
	if int(plan["toMove"].(float64)) != 2 {
		t.Fatalf("should plan 2 moves: %v", plan)
	}

	res := postJSON(t, ts, "/api/maintenance/layout/apply", map[string]any{})
	if res["ok"] != true {
		t.Fatalf("apply failed: %v", res)
	}
	wantPektino := filepath.Join(s.paths.Content, "pektino@aaaa.mp4")
	wantYoutube := filepath.Join(s.paths.Content, "youtube@"+ytUID+".mp4")
	for _, p := range []string{wantPektino, wantYoutube} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("flat file missing %s: %v", p, err)
		}
	}
	for _, p := range []string{oldPektino, oldYoutube} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("old file should be moved: %s", p)
		}
	}
	if _, err := os.Stat(unknown); err != nil {
		t.Fatalf("unregistered file must stay: %v", err)
	}
	got, ok, err := s.st.GetRow("pektino@aaaa")
	if err != nil || !ok || got.FilePath != wantPektino || got.FileName != "pektino@aaaa.mp4" || got.FileSize != "13" {
		t.Fatalf("row not updated: %+v %v", got, err)
	}
	if got.Title != "P" || got.Fav != "1" || got.Rating != "5" || got.FileAddedAt != "2026-01-02 00:00:00" || got.Status != "done" {
		t.Fatalf("business fields must survive migration: %+v", got)
	}
	gotY, _, _ := s.st.GetRow("youtube@yt1")
	if gotY.FilePath != wantYoutube {
		t.Fatalf("engine no longer part of path: %+v", gotY)
	}

	// 迁移后按 token 仍能播放到新位置。
	s.mu.RLock()
	file, ok := resolveFileIn(s.rows, s.index, s.paths.Content, "pektino@aaaa")
	s.mu.RUnlock()
	if !ok || file != wantPektino {
		t.Fatalf("resolveFileIn after migration = %q, %v", file, ok)
	}
	// 新布局不再产生 local 重复条目；未登记文件按原有语义导入为新行（只应 1 条）。
	if added, _, err := s.importProjectFiles(); err != nil || added != 1 {
		t.Fatalf("only the unregistered file should be imported: added=%d err=%v", added, err)
	}

	// 撤销：文件与台账路径回到原位置。
	rb := postJSON(t, ts, "/api/maintenance/layout/rollback", map[string]any{})
	if rb["ok"] != true {
		t.Fatalf("rollback failed: %v", rb)
	}
	if _, err := os.Stat(oldPektino); err != nil {
		t.Fatalf("rolled back file missing: %v", err)
	}
	got, _, _ = s.st.GetRow("pektino@aaaa")
	if got.FilePath != oldPektino || got.FileName != "aaaa.mp4" {
		t.Fatalf("row not rolled back: %+v", got)
	}
	if _, err := os.Stat(wantPektino); !os.IsNotExist(err) {
		t.Fatal("new flat file should be moved back")
	}
}

func TestMediaLayoutConflictDoesNotOverwrite(t *testing.T) {
	s, ts := newP3Server(t)
	oldPath := filepath.Join(s.paths.Content, "pektino", "aaaa.mp4")
	writeMediaFile(t, oldPath, "row-video")
	existing := filepath.Join(s.paths.Content, "pektino@aaaa.mp4")
	writeMediaFile(t, existing, "other-video")

	row := model.Row{Token: "pektino@aaaa", Source: "pektino", SourceID: "aaaa", Title: "P", Status: "done",
		FileName: "aaaa.mp4", FilePath: oldPath, FileSize: "9"}
	if err := s.st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	if _, err := s.Scan(false); err != nil {
		t.Fatal(err)
	}
	res := postJSON(t, ts, "/api/maintenance/layout/apply", map[string]any{})
	if res["ok"] != true {
		t.Fatalf("apply failed: %v", res)
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "other-video" {
		t.Fatalf("existing target was overwritten: %q %v", data, err)
	}
	got, _, _ := s.st.GetRow("pektino@aaaa")
	if got.FilePath == existing || !strings.HasPrefix(filepath.Base(got.FilePath), "pektino@aaaa~") {
		t.Fatalf("conflicting target should get a stable suffix: %+v", got)
	}
	if _, err := os.Stat(got.FilePath); err != nil {
		t.Fatalf("migrated file missing at %s: %v", got.FilePath, err)
	}
}

func TestMediaLayoutResumeFromMovedJournal(t *testing.T) {
	s, _ := newP3Server(t)
	oldPath := filepath.Join(s.paths.Content, "pektino", "aaaa.mp4")
	newPath := filepath.Join(s.paths.Content, "pektino@aaaa.mp4")
	row := model.Row{Token: "pektino@aaaa", Source: "pektino", SourceID: "aaaa", Status: "done",
		FileName: "aaaa.mp4", FilePath: oldPath, FileSize: "9"}
	if err := s.st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	// 模拟：文件已改名到新位置、日志写了 moved，但进程在写台账前退出。
	writeMediaFile(t, newPath, "row-video")
	j := &mediaLayoutJournal{
		Version: 1, ID: "layout-crash", State: "running", StartedAt: "2026-01-01 00:00:00",
		Items: []mediaLayoutItem{{Token: "pektino@aaaa", Source: "pektino", OldPath: oldPath, NewPath: newPath, Size: 9, Mtime: "2026-01-01 00:00:00", State: "moved"}},
	}
	if err := s.saveMediaLayoutJournal(j); err != nil {
		t.Fatal(err)
	}
	if n := s.resumeMediaLayout(); n != 1 {
		t.Fatalf("resume touched %d items, want 1", n)
	}
	got, _, _ := s.st.GetRow("pektino@aaaa")
	if got.FilePath != newPath || got.FileName != "pektino@aaaa.mp4" {
		t.Fatalf("resume did not commit row: %+v", got)
	}
	saved, err := s.loadMediaLayoutJournal()
	if err != nil || saved.State != "completed" {
		t.Fatalf("journal should be completed: %+v %v", saved, err)
	}
	// 再跑一次是空操作。
	if n := s.resumeMediaLayout(); n != 0 {
		t.Fatalf("second resume should be no-op, touched %d", n)
	}
}

func TestMediaLayoutBlocksWhileTranscoding(t *testing.T) {
	s, ts := newP3Server(t)
	oldPath := filepath.Join(s.paths.Content, "pektino", "aaaa.mp4")
	writeMediaFile(t, oldPath, "row-video")
	row := model.Row{Token: "pektino@aaaa", Source: "pektino", SourceID: "aaaa", Status: "done",
		FileName: "aaaa.mp4", FilePath: oldPath, FileSize: "9"}
	if err := s.st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	s.transcodeMu.Lock()
	s.transcode = &transcodeJob{Running: true, State: "running"}
	s.transcodeMu.Unlock()
	out := postJSON(t, ts, "/api/maintenance/layout/apply", map[string]any{})
	if out["ok"] == true || out["error"] == nil {
		t.Fatalf("apply should be blocked while transcoding: %v", out)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("blocked migration must not move files: %v", err)
	}
}

func TestScanBindsFlatFileByUID(t *testing.T) {
	s, ts := newP3Server(t)
	uid := model.MediaUID("demo", "42", "demo@42")
	flat := filepath.Join(s.paths.Content, "demo@"+uid+".mp4")
	writeMediaFile(t, flat, "flat-video")
	row := model.Row{Token: "demo@42", Source: "demo", SourceID: "42", Title: "D", Status: "new"}
	if err := s.st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	out := postJSON(t, ts, "/api/scan", map[string]any{})
	if out["ok"] != true {
		t.Fatalf("scan failed: %v", out)
	}
	got, _, _ := s.st.GetRow("demo@42")
	if got.Status != "done" || got.FilePath != flat || got.FileName != "demo@"+uid+".mp4" {
		t.Fatalf("flat file not bound by UID: %+v", got)
	}
	if added, _, ierr := s.importProjectFiles(); ierr != nil || added != 0 {
		t.Fatalf("flat file should not add a local duplicate: added=%d err=%v", added, ierr)
	}
}

func TestRelinkMediaLocationsAfterRestore(t *testing.T) {
	s, _ := newP3Server(t)
	uid := model.MediaUID("youtube", "yt1", "youtube@yt1")
	flat := filepath.Join(s.paths.Content, "youtube@"+uid+".mp4")
	writeMediaFile(t, flat, "flat-video")
	row := model.Row{Token: "youtube@yt1", UID: uid, Source: "youtube", SourceID: "yt1", Title: "Y", Status: "done",
		FileName: uid + ".mp4", FilePath: filepath.Join(s.paths.Content, "ytdlp", "youtube", uid+".mp4"), FileSize: "10"}
	if err := s.st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	// 模拟恢复旧数据库前保存的位置对照表。
	if err := backup.SaveMediaLocations(s.paths, []backup.MediaLocation{{UID: uid, Token: "youtube@yt1", Path: flat}}); err != nil {
		t.Fatal(err)
	}
	if n := s.relinkMediaLocations(); n != 1 {
		t.Fatalf("relinked %d rows, want 1", n)
	}
	got, _, _ := s.st.GetRow("youtube@yt1")
	if got.FilePath != flat || got.FileName != "youtube@"+uid+".mp4" {
		t.Fatalf("row not relinked to the actual file: %+v", got)
	}
	if got.Title != "Y" || got.Status != "done" {
		t.Fatalf("business fields must survive relink: %+v", got)
	}
	if left := backup.PendingMediaLocations(s.paths); left != nil {
		t.Fatalf("locations should be consumed: %+v", left)
	}
}
