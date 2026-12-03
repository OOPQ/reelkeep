package store

import (
	"path/filepath"
	"testing"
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
