package rank

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

func TestResolveEntryProvider(t *testing.T) {
	cases := []struct {
		chart string
		info  ytdlp.Info
		want  string
	}{
		{"ytdlp", ytdlp.Info{ExtractorKey: "Youtube"}, "youtube"},
		{"", ytdlp.Info{ExtractorKey: "BiliBili"}, "bilibili"},
		{"ytdlp", ytdlp.Info{ExtractorKey: "Generic"}, "web"},
		{"bilibili", ytdlp.Info{ExtractorKey: "Youtube"}, "bilibili"},
	}
	for _, c := range cases {
		if got := resolveEntryProvider(c.chart, c.info); got != c.want {
			t.Fatalf("%q/%q -> %q, want %q", c.chart, c.info.ExtractorKey, got, c.want)
		}
	}
}

func TestPickThumbnail(t *testing.T) {
	info := ytdlp.Info{
		Thumbnail: "",
		Thumbnails: []ytdlp.Thumbnail{
			{URL: "small", Width: 100, Height: 100},
			{URL: "large", Width: 800, Height: 450},
		},
	}
	if got := pickThumbnail(info, "youtube", "abc"); got != "large" {
		t.Fatalf("thumbnail = %q", got)
	}
	if got := pickThumbnail(ytdlp.Info{}, "youtube", "abc"); got != "https://i.ytimg.com/vi/abc/hqdefault.jpg" {
		t.Fatalf("youtube fallback = %q", got)
	}
	if got := pickThumbnail(ytdlp.Info{}, "web", "abc"); got != "" {
		t.Fatalf("generic fallback = %q", got)
	}
}
