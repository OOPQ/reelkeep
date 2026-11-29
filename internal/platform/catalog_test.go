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
