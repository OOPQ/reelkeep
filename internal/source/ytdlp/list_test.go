package ytdlp

import (
	"context"
	"testing"

	"github.com/OOPQ/reelkeep/internal/source"
	yt "github.com/OOPQ/reelkeep/internal/ytdlp"
)

type fakeLister struct {
	urls []string
}

func (f *fakeLister) Available() bool                         { return true }
func (f *fakeLister) Version(context.Context) (string, error) { return "test", nil }
func (f *fakeLister) List(_ context.Context, rawURL string, _ int) ([]yt.Info, error) {
	f.urls = append(f.urls, rawURL)
	return []yt.Info{{
		ID: "vid-" + rawURL[len(rawURL)-1:], Title: "Demo",
		WebpageURL: "https://www.youtube.com/watch?v=" + rawURL[len(rawURL)-1:],
		Extractor:  "Youtube", ExtractorKey: "Youtube",
	}}, nil
}

func TestListAdapterPages(t *testing.T) {
	f := &fakeLister{}
	ls := NewList(f, "yt-test", "YT Test", "https://www.youtube.com/playlist?list=x&page={page}", "youtube", 10)
	refs, err := ls.List(context.Background(), source.ListRequest{Rank: "weekly", Pages: []int{1, 2}, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("refs = %+v", refs)
	}
	if refs[0].Provider != "youtube" || refs[0].Page != 1 || refs[1].Page != 2 {
		t.Fatalf("refs = %+v", refs)
	}
	if len(f.urls) != 2 || f.urls[0] != "https://www.youtube.com/playlist?list=x&page=1" {
		t.Fatalf("urls = %v", f.urls)
	}
}
