package api

import (
	"encoding/json"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func TestInboxApplyBatchCommitsItemsAndStatuses(t *testing.T) {
	_, st, ts, _ := newAcceptanceServer(t)

	row := model.Row{
		Token: "apply@1", Source: "demo", SourceID: "1", Title: "Batch apply",
		URL: "https://example.com/1.mp4", PageURL: "https://example.com/1",
		DownloadKind: "http",
	}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	items, err := st.UpsertInboxItems([]model.InboxItem{
		{
			Kind: "chart", URL: row.URL, PageURL: row.PageURL, Token: row.Token,
			Source: row.Source, Title: row.Title, Status: "pending", RowJSON: string(raw),
		},
		{
			Kind: "chart", URL: "https://example.com/bad", Token: "apply@bad",
			Status: "pending", RowJSON: "{not-json",
		},
		{
			Kind: "link", URL: "https://example.com/resolve", Token: "apply@resolve",
			Status: "pending",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{items[0].ID, items[1].ID, items[2].ID}
	status, out := postJSONAccept(t, ts, "/api/inbox/apply", map[string]any{"ids": ids})
	if status != 200 || out["ok"] != true {
		t.Fatalf("apply status=%d out=%v", status, out)
	}
	if out["applied"] != float64(1) || out["failed"] != float64(1) {
		t.Fatalf("counts = %v", out)
	}
	if needs, _ := out["needsResolve"].([]any); len(needs) != 1 {
		t.Fatalf("needsResolve = %v", out["needsResolve"])
	}

	got, ok, err := st.GetRow("apply@1")
	if err != nil || !ok {
		t.Fatalf("item not written: ok=%v err=%v", ok, err)
	}
	if got.Title != "Batch apply" || got.URL != row.URL {
		t.Fatalf("item = %+v", got)
	}
	all, _, err := st.ListInboxItems(store.InboxFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, item := range all {
		statuses[item.Token] = item.Status
	}
	if statuses["apply@1"] != "added" {
		t.Fatalf("applied inbox status = %q", statuses["apply@1"])
	}
	if statuses["apply@bad"] != "failed" {
		t.Fatalf("bad inbox status = %q", statuses["apply@bad"])
	}
	if statuses["apply@resolve"] != "pending" {
		t.Fatalf("resolve inbox status = %q", statuses["apply@resolve"])
	}
}
