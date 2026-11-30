package api

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

func TestChartEntryLifecycleStatusAndFilter(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	svc := rankpkg.New(st)
	if err := svc.EnsureCharts([]model.RankChart{{ID: "lifecycle", Name: "Lifecycle", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	s.SetRank(svc)

	if err := st.UpsertRows([]model.Row{
		{Token: "active", UID: "uid-active", Source: "demo", SourceID: "a", Status: "new", Title: "Active"},
		{Token: "recycled", UID: "uid-recycled", Source: "demo", SourceID: "r", Status: "new", Title: "Recycled"},
		{Token: "deleted", UID: "uid-deleted", Source: "demo", SourceID: "d", Status: "new", Title: "Deleted"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.Trash([]string{"recycled"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RemovePermanently([]string{"deleted"}, []model.DeletedToken{{Token: "deleted", Source: "demo", Title: "Deleted"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertInboxItems([]model.InboxItem{{
		Kind: "chart", ChartID: "lifecycle", URL: "https://example.com/pending",
		Token: "pending", Status: "pending", Title: "Pending",
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveRankSnapshot(model.RankSnapshot{
		ChartID: "lifecycle", Status: "ok",
		Entries: []model.RankEntry{
			{Rank: 1, Token: "active", UID: "uid-active", Title: "Active"},
			{Rank: 2, Token: "recycled", UID: "uid-recycled", Title: "Recycled"},
			{Rank: 3, Token: "deleted", UID: "uid-deleted", Title: "Deleted"},
			{Rank: 4, Token: "pending", UID: "uid-pending", Title: "Pending"},
			{Rank: 5, Token: "new", UID: "uid-new", Title: "New"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	status := getJSON(t, ts, "/api/charts/lifecycle/inbox-status")
	statuses, _ := status["statuses"].(map[string]any)
	for token, want := range map[string]string{
		"active": "added", "recycled": "recycled", "deleted": "deleted",
		"pending": "pending", "new": "new",
	} {
		if token == "new" {
			if _, ok := statuses[token]; ok {
				t.Fatalf("unimported token should not have an explicit status: %v", statuses)
			}
			continue
		}
		if statuses[token] != want {
			t.Fatalf("%s status = %v, want %s (all=%v)", token, statuses[token], want, statuses)
		}
	}

	for filter, token := range map[string]string{
		"added": "active", "recycled": "recycled", "deleted": "deleted",
		"pending": "pending", "new": "new",
	} {
		out := getJSON(t, ts, "/api/charts/lifecycle/latest?status="+filter+"&offset=0&limit=20")
		if out["total"] != float64(1) {
			t.Fatalf("filter %s total = %v, want 1 (%v)", filter, out["total"], out)
		}
		snap, _ := out["snapshot"].(map[string]any)
		entries, _ := snap["entries"].([]any)
		if len(entries) != 1 {
			t.Fatalf("filter %s entries = %v", filter, entries)
		}
		entry, _ := entries[0].(map[string]any)
		if entry["token"] != token {
			t.Fatalf("filter %s returned %v, want %s", filter, entry["token"], token)
		}
	}
}
