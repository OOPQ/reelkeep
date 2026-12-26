package store

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func openTaxonomyStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestTagsReturnTimestampsAndTouchOnMembership(t *testing.T) {
	st := openTaxonomyStore(t)
	id, err := st.CreateTag("标签A", "#4f8cff")
	if err != nil {
		t.Fatal(err)
	}
	list, err := st.Tags()
	if err != nil || len(list) != 1 {
		t.Fatalf("tags = %+v, err=%v", list, err)
	}
	if list[0].CreatedAt == "" || list[0].UpdatedAt == "" {
		t.Fatalf("标签应返回时间字段: %+v", list[0])
	}
	if _, err := st.db.Exec("UPDATE tags SET updated_at = '2000-01-01 00:00:00' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if err := st.AddToTag(id, []string{"token-a"}); err != nil {
		t.Fatal(err)
	}
	list, _ = st.Tags()
	if list[0].UpdatedAt == "2000-01-01 00:00:00" {
		t.Fatalf("加入标签后应刷新 updated_at: %+v", list[0])
	}
}

func TestMergeTagTouchesTarget(t *testing.T) {
	st := openTaxonomyStore(t)
	source, err := st.CreateTag("来源", "")
	if err != nil {
		t.Fatal(err)
	}
	target, err := st.CreateTag("目标", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("UPDATE tags SET updated_at = '2000-01-01 00:00:00' WHERE id = ?", target); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeTag(source, target); err != nil {
		t.Fatal(err)
	}
	list, _ := st.Tags()
	if len(list) != 1 || list[0].ID != target {
		t.Fatalf("合并后只剩目标: %+v", list)
	}
	if list[0].UpdatedAt == "2000-01-01 00:00:00" {
		t.Fatalf("合并后应刷新目标 updated_at: %+v", list[0])
	}
}

func TestTaxonomyCountsExcludeRecycledItems(t *testing.T) {
	st := openTaxonomyStore(t)
	if err := st.UpsertRows([]model.Row{
		{Token: "tagged@a", Source: "demo", SourceID: "a", Status: "new"},
		{Token: "tagged@b", Source: "demo", SourceID: "b", Status: "recycled"},
	}); err != nil {
		t.Fatal(err)
	}
	tagID, err := st.CreateTag("常用", "")
	if err != nil {
		t.Fatal(err)
	}
	collectionID, err := st.CreateCollection("系列", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddToTag(tagID, []string{"tagged@a", "tagged@b"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddToCollection(collectionID, []string{"tagged@a", "tagged@b"}); err != nil {
		t.Fatal(err)
	}

	tags, err := st.Tags()
	if err != nil || len(tags) != 1 {
		t.Fatalf("tags = %+v err=%v", tags, err)
	}
	if tags[0].Count != 1 {
		t.Fatalf("recycled items must not count: %+v", tags[0])
	}
	if tags[0].LastUsedAt == "" {
		t.Fatalf("lastUsedAt should be set: %+v", tags[0])
	}
	collections, err := st.Collections()
	if err != nil || len(collections) != 1 {
		t.Fatalf("collections = %+v err=%v", collections, err)
	}
	if collections[0].Count != 1 {
		t.Fatalf("recycled items must not count: %+v", collections[0])
	}
}

func TestEnsureTagReusesNameAndAddsTokens(t *testing.T) {
	st := openTaxonomyStore(t)
	if err := st.UpsertRows([]model.Row{{Token: "ensure@a", Source: "demo", SourceID: "a", Status: "new"}}); err != nil {
		t.Fatal(err)
	}
	id, existing, err := st.EnsureTag("系列", "", []string{"ensure@a"})
	if err != nil || existing {
		t.Fatalf("first ensure id=%d existing=%v err=%v", id, existing, err)
	}
	reused, existing, err := st.EnsureTag("  系列  ", "", []string{"ensure@a"})
	if err != nil || !existing || reused != id {
		t.Fatalf("second ensure id=%d existing=%v err=%v", reused, existing, err)
	}
	tags, _ := st.Tags()
	if len(tags) != 1 || tags[0].Count != 1 {
		t.Fatalf("tags = %+v", tags)
	}
}

func TestEnsureCollectionReusesNameAndAddsTokens(t *testing.T) {
	st := openTaxonomyStore(t)
	if err := st.UpsertRows([]model.Row{{Token: "ensure@b", Source: "demo", SourceID: "b", Status: "new"}}); err != nil {
		t.Fatal(err)
	}
	id, existing, err := st.EnsureCollection("合集", "", []string{"ensure@b"})
	if err != nil || existing {
		t.Fatalf("first ensure id=%d existing=%v err=%v", id, existing, err)
	}
	reused, existing, err := st.EnsureCollection("合集", "", nil)
	if err != nil || !existing || reused != id {
		t.Fatalf("second ensure id=%d existing=%v err=%v", reused, existing, err)
	}
	collections, _ := st.Collections()
	if len(collections) != 1 || collections[0].Count != 1 {
		t.Fatalf("collections = %+v", collections)
	}
}

func TestMergeCollectionTouchesTarget(t *testing.T) {
	st := openTaxonomyStore(t)
	source, err := st.CreateCollection("来源", "")
	if err != nil {
		t.Fatal(err)
	}
	target, err := st.CreateCollection("目标", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("UPDATE collections SET updated_at = '2000-01-01 00:00:00' WHERE id = ?", target); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeCollection(source, target); err != nil {
		t.Fatal(err)
	}
	list, _ := st.Collections()
	if len(list) != 1 || list[0].ID != target {
		t.Fatalf("合并后只剩目标: %+v", list)
	}
	if list[0].UpdatedAt == "2000-01-01 00:00:00" {
		t.Fatalf("合并后应刷新目标 updated_at: %+v", list[0])
	}
}
