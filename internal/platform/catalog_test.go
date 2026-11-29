package platform

import "testing"

func TestFindAndFilter(t *testing.T) {
	if p, ok := Find("tiktok"); !ok || p.ID != "tiktok" {
		t.Fatalf("find tiktok = %+v %v", p, ok)
	}
	if p, ok := Find("抖音国际版"); !ok || p.ID != "tiktok" {
		t.Fatalf("find alias = %+v %v", p, ok)
	}
	if got := Filter("tt"); len(got) == 0 || got[0].ID != "tiktok" {
		t.Fatalf("filter tt = %+v", got)
	}
	if got := Filter("zzzz"); len(got) != 0 {
		t.Fatalf("unexpected = %+v", got)
	}
}

func TestMergeKeepsFeaturedFirstAndDedupes(t *testing.T) {
	all := Merge(Catalog(), []string{"TikTok", "youtube:tab", "Generic", "SomeSite"})
	if !all[0].Featured || !all[1].Featured {
		t.Fatalf("featured not first: %+v", all[:2])
	}
	counts := map[string]int{}
	for _, p := range all {
		counts[p.ID]++
	}
	if counts["tiktok"] != 1 || counts["youtube"] != 1 {
		t.Fatalf("curated duplicate: %+v", counts)
	}
	if _, ok := FindIn(all, "somesite"); !ok {
		t.Fatal("generic extractor missing")
	}
}
