package store

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestExistingTokensForLibraryStatus(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertRows([]model.Row{
		{Token: "demo@a", Source: "demo", SourceID: "a"},
		{Token: "demo@b", Source: "demo", SourceID: "b"},
	}); err != nil {
		t.Fatal(err)
	}
	present, err := st.ExistingTokens([]string{"demo@a", "demo@missing"})
	if err != nil {
		t.Fatal(err)
	}
	if !present["demo@a"] || present["demo@missing"] {
		t.Fatalf("present = %#v", present)
	}
}

func TestInboxStatusByChart(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	items, err := st.UpsertInboxItems([]model.InboxItem{
		{URL: "https://example.com/a", ChartID: "chart-a", Token: "demo@a", Status: "pending"},
		{URL: "https://example.com/b", ChartID: "chart-a", Token: "demo@b", Status: "pending"},
		{URL: "https://example.com/c", ChartID: "chart-b", Token: "demo@c", Status: "pending"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items = %d", len(items))
	}
	if err := st.SetInboxStatus([]int64{items[0].ID}, "added"); err != nil {
		t.Fatal(err)
	}

	statuses, counts, err := st.InboxStatusByChart("chart-a")
	if err != nil {
		t.Fatal(err)
	}
	if statuses["demo@a"] != "added" || statuses["demo@b"] != "pending" {
		t.Fatalf("statuses = %#v", statuses)
	}
	if counts["added"] != 1 || counts["pending"] != 1 {
		t.Fatalf("counts = %#v", counts)
	}
	if _, ok := statuses["demo@c"]; ok {
		t.Fatal("chart-b token leaked into chart-a statuses")
	}
}
