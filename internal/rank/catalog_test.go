package rank

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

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

func TestYouTubeChannelCatalog(t *testing.T) {
	items := YouTubeChannelCatalog([]ytdlp.Info{
		{Channel: "A", ChannelURL: "https://www.youtube.com/@a"},
		{Channel: "A", ChannelURL: "https://www.youtube.com/@a"},
		{Uploader: "B", UploaderURL: "https://www.youtube.com/@b"},
	}, 10)
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].URL != "https://www.youtube.com/@a/videos" || items[0].Provider != "youtube" {
		t.Fatalf("first = %+v", items[0])
	}
}

func TestCatalogFromSourceRank(t *testing.T) {
	it := CatalogFromSourceRank("demo", "Demo", "demo", source.Rank{Key: "weekly", Label: "周榜", Group: "榜单"})
	if it.ID != "src-demo-weekly" || it.Engine != "rule" || it.SourceID != "demo" || it.ChartKey != "weekly" {
		t.Fatalf("catalog item = %+v", it)
	}
	chart := AsChart(it)
	if chart.ID != it.ID || chart.Engine != "rule" || chart.SourceID != "demo" || chart.ChartKey != "weekly" || chart.Origin != "source" {
		t.Fatalf("chart = %+v", chart)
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
