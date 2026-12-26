package api

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestTaxonomyCreateWithTokensAndUsage(t *testing.T) {
	_, st, ts, _ := newAcceptanceServer(t)
	if err := st.UpsertRows([]model.Row{
		{Token: "tax@a", Source: "demo", SourceID: "a", Status: "new"},
		{Token: "tax@b", Source: "demo", SourceID: "b", Status: "recycled"},
	}); err != nil {
		t.Fatal(err)
	}

	status, created := postJSONAccept(t, ts, "/api/tags", map[string]any{
		"action": "create", "name": "测试标签", "tokens": []string{"tax@a", "tax@b"},
	})
	if status != 200 || created["ok"] != true || created["existing"] == true {
		t.Fatalf("create tag status=%d body=%v", status, created)
	}
	tagID := created["id"]

	tags := getJSON(t, ts, "/api/tags?token=tax%40a")
	items, _ := tags["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("tags = %v", tags)
	}
	tag, _ := items[0].(map[string]any)
	if tag["has"] != true || tag["count"] != float64(1) || tag["lastUsedAt"] == "" {
		t.Fatalf("tag view = %v", tag)
	}

	status, reused := postJSONAccept(t, ts, "/api/tags", map[string]any{
		"action": "create", "name": "  测试标签  ", "tokens": []string{"tax@a"},
	})
	if status != 200 || reused["existing"] != true || reused["id"] != tagID {
		t.Fatalf("reuse tag status=%d body=%v", status, reused)
	}
	if list := getJSON(t, ts, "/api/tags"); len(list["items"].([]any)) != 1 {
		t.Fatalf("duplicate tags created: %v", list)
	}

	status, collection := postJSONAccept(t, ts, "/api/collections", map[string]any{
		"action": "create", "name": "测试合集", "tokens": []string{"tax@a"},
	})
	if status != 200 || collection["ok"] != true {
		t.Fatalf("create collection status=%d body=%v", status, collection)
	}
	collectionID := collection["id"]
	collections := getJSON(t, ts, "/api/collections?token=tax%40a")
	collectionItems, _ := collections["items"].([]any)
	if len(collectionItems) != 1 {
		t.Fatalf("collections = %v", collections)
	}
	view, _ := collectionItems[0].(map[string]any)
	if view["has"] != true || view["count"] != float64(1) || view["lastUsedAt"] == "" {
		t.Fatalf("collection view = %v", view)
	}

	status, reusedCollection := postJSONAccept(t, ts, "/api/collections", map[string]any{
		"action": "create", "name": "测试合集", "tokens": []string{"tax@a"},
	})
	if status != 200 || reusedCollection["existing"] != true || reusedCollection["id"] != collectionID {
		t.Fatalf("reuse collection status=%d body=%v", status, reusedCollection)
	}
}
