package api

import (
	"context"
	"os"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func TestStateIncludesCoverRef(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	row := model.Row{
		Token: "cover-state", Status: "new", Source: "local", Title: "Cover",
		CoverURL: "https://example.com/cover.jpg", PageURL: "https://example.com/page",
	}
	if err := st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	uid := s.coverUID(row)
	if err := st.EnsureCoverAsset(uid, row.CoverURL, "remote"); err != nil {
		t.Fatal(err)
	}
	state := getJSON(t, ts, "/api/state")
	rows, _ := state["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	r, _ := rows[0].(map[string]any)
	cover, _ := r["cover"].(map[string]any)
	if cover == nil || cover["state"] != "queued" {
		t.Fatalf("cover ref = %v", r["cover"])
	}
	s.covers.SetImageFetch(func(string) ([]byte, error) { return makeJPEG(t), nil })
	s.covers.ProcessAsset(context.Background(), store.CoverAsset{UID: uid, SourceURL: row.CoverURL})
	state = getJSON(t, ts, "/api/state")
	rows, _ = state["rows"].([]any)
	r, _ = rows[0].(map[string]any)
	cover, _ = r["cover"].(map[string]any)
	if cover == nil || cover["state"] != "ready" || cover["version"] == "" {
		t.Fatalf("ready cover ref = %v", r["cover"])
	}
}

func TestCoverWorkerBumpsRevision(t *testing.T) {
	s, st, _, _ := newAcceptanceServer(t)
	row := model.Row{
		Token: "cover-bump", Status: "new", Source: "local", Title: "Cover",
		CoverURL: "https://example.com/cover.jpg", PageURL: "https://example.com/page",
	}
	if err := st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	s.covers.SetImageFetch(func(string) ([]byte, error) { return makeJPEG(t), nil })
	s.covers.ProcessAsset(context.Background(), store.CoverAsset{UID: s.coverUID(row), SourceURL: row.CoverURL})
	if _, err := os.Stat(s.coverPath(row.Token)); err != nil {
		t.Fatalf("cover was not written: %v", err)
	}
	s.mu.RLock()
	rev := s.coverRev
	s.mu.RUnlock()
	if rev == 0 {
		t.Fatal("cover revision should change")
	}
	asset, ok, err := st.CoverAsset(s.coverUID(row))
	if err != nil || !ok || asset.State != "ready" || asset.Version == "" {
		t.Fatalf("cover asset = %+v ok=%v err=%v", asset, ok, err)
	}
}
