package api

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

func findCatalogItem(t *testing.T, state map[string]any, key string) map[string]any {
	t.Helper()
	items, _ := state["sourceCatalog"].([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		if item != nil && item["key"] == key {
			return item
		}
	}
	return nil
}

// TestSourceCatalogAndAliasFilter 覆盖来源目录与「合并源别名」筛选。
func TestSourceCatalogAndAliasFilter(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	s.reg.Add(source.Manifest{
		Key: "qise", Name: "Qise / 91", Enabled: true,
		Capabilities: []string{"scrape", "detail", "download"},
		Ranks:        []source.Rank{{Key: "latest", Label: "最近更新"}},
	}, &fakeURLSource{})
	s.reg.RegisterAlias("qise-video", "qise")

	if err := st.UpsertRows([]model.Row{
		{Token: "qise@1", Status: "new", Source: "qise"},
		{Token: "qise@2", Status: "new", Source: "qise"},
		{Token: "qise-video@1", Status: "new", Source: "qise-video"},
		{Token: "yt@1", Status: "new", Source: "youtube"},
		{Token: "local@1", Status: "new", Source: "local"},
		{Token: "other@1", Status: "new", Source: "other"},
		{Token: "unknown@1", Status: "new", Source: ""},
	}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)

	state := getJSON(t, ts, "/api/state")
	qise := findCatalogItem(t, state, "qise")
	if qise == nil {
		t.Fatal("sourceCatalog 缺少 qise")
	}
	if qise["kind"] != "builtin" || qise["enabled"] != true || qise["label"] != "Qise / 91" {
		t.Fatalf("qise 目录项不对: %+v", qise)
	}
	aliases, _ := qise["aliases"].([]any)
	if len(aliases) != 1 || aliases[0] != "qise-video" {
		t.Fatalf("qise aliases = %v", aliases)
	}
	if ranks, _ := qise["ranks"].([]any); len(ranks) != 1 {
		t.Fatalf("qise ranks = %v", qise["ranks"])
	}
	if findCatalogItem(t, state, "qise-video") != nil {
		t.Fatal("别名不应单独出现在 sourceCatalog")
	}
	if yt := findCatalogItem(t, state, "youtube"); yt == nil || yt["label"] != "YouTube" || yt["kind"] != "provider" {
		t.Fatalf("youtube 目录项不对: %+v", yt)
	}
	if local := findCatalogItem(t, state, "local"); local == nil || local["label"] != "本地" || local["kind"] != "internal" {
		t.Fatalf("local 目录项不对: %+v", local)
	}
	if other := findCatalogItem(t, state, "other"); other == nil || other["label"] != "其他" || other["kind"] != "internal" {
		t.Fatalf("other 目录项不对: %+v", other)
	}

	cases := []struct {
		source string
		want   int
	}{
		{"qise", 3},
		{"qise-video", 3},
		{"QISE", 3},
		{"other", 1},
		{"local", 1},
		{"unknown", 1},
	}
	for _, tc := range cases {
		t.Run("source="+tc.source, func(t *testing.T) {
			resp := getJSON(t, ts, "/api/rows?limit=50&source="+tc.source)
			total, _ := resp["total"].(float64)
			if int(total) != tc.want {
				t.Fatalf("source=%s total=%v want %d (rows=%v)", tc.source, resp["total"], tc.want, resp["rows"])
			}
		})
	}
}
