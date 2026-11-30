package api

import (
	"net/http/httptest"
	"testing"

	"github.com/OOPQ/reelkeep/internal/store"
)

func applyAllInbox(t *testing.T, st *store.Store, ts *httptest.Server) {
	t.Helper()
	items, _, err := st.ListInboxItems(store.InboxFilter{Status: "pending", Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		return
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	_, out := postJSONAccept(t, ts, "/api/inbox/apply", map[string]any{"ids": ids})
	if out["ok"] != true {
		t.Fatalf("apply inbox failed: %v", out)
	}
}
