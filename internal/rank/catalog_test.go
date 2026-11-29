package rank

import "testing"

func TestBilibiliCatalogAndFilter(t *testing.T) {
	items := BilibiliCatalog()
	if len(items) < 10 {
		t.Fatalf("catalog too small: %d", len(items))
	}
	seen := map[string]bool{}
	for _, it := range items {
		if seen[it.ID] {
			t.Fatalf("duplicate id: %s", it.ID)
		}
		seen[it.ID] = true
	}
	got := FilterCatalog(items, "动画")
	if len(got) == 0 || got[0].Provider != "bilibili" {
		t.Fatalf("filter 动画 = %+v", got)
	}
	if got := FilterCatalog(items, "bilibili rid 3"); len(got) == 0 {
		t.Fatal("fuzzy filter missed rid 3")
	}
	if got := FilterCatalog(items, "zzzz"); len(got) != 0 {
		t.Fatalf("unexpected matches: %+v", got)
	}
}

func TestCatalogFromListSource(t *testing.T) {
	it := CatalogFromListSource("youtube-channel", "YouTube", "youtube", "https://example.com/list")
	if it.ID != "ytdlp-youtube-channel" || it.Engine != "ytdlp" || it.Kind != "latest" {
		t.Fatalf("catalog item = %+v", it)
	}
	if chart := AsChart(it); chart.ID != it.ID || chart.Enabled != true {
		t.Fatalf("chart = %+v", chart)
	}
}
