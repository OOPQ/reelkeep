package source

import (
	"context"
	"errors"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

type fakeDetailer struct {
	rows map[string]model.Row
	fail map[string]bool
}

func (f *fakeDetailer) ScrapeURL(_ context.Context, rawURL string) (model.Row, error) {
	if f.fail[rawURL] {
		return model.Row{}, errors.New("detail failed")
	}
	r, ok := f.rows[rawURL]
	if !ok {
		return model.Row{}, errors.New("missing")
	}
	return r, nil
}

func TestListSourceAdapter(t *testing.T) {
	ls := &LegacyList{Src: &fakeListSource{rows: []model.Row{
		{Source: "youtube", SourceID: "a", PageURL: "https://youtu.be/a", Title: "A", Rank: "weekly", Page: "1"},
		{Source: "youtube", SourceID: "b", PageURL: "https://youtu.be/b", Title: "B"},
	}}, Key: "list", Name: "List", ProviderID: "youtube"}
	detail := &fakeDetailer{rows: map[string]model.Row{
		"https://youtu.be/a": {Token: "youtube@a", Source: "youtube", SourceID: "a", URL: "https://cdn/a.mp4"},
		"https://youtu.be/b": {Token: "youtube@b", Source: "youtube", SourceID: "b", URL: "https://cdn/b.mp4"},
	}}
	adapter := &ListSourceAdapter{List: ls, Detail: detail}
	var rows []model.Row
	err := adapter.Scrape(context.Background(), ScrapeRequest{Rank: "weekly"}, func(r model.Row) error {
		rows = append(rows, r)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Rank != "weekly" || rows[0].Page != "1" || rows[1].Title != "B" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestListSourceAdapterSkipsKnownDetail(t *testing.T) {
	ls := &LegacyList{Src: &fakeListSource{rows: []model.Row{
		{Source: "youtube", SourceID: "a", PageURL: "https://youtu.be/a"},
		{Source: "youtube", SourceID: "b", PageURL: "https://youtu.be/b"},
	}}, Key: "list", Name: "List", ProviderID: "youtube"}
	detail := &fakeDetailer{
		rows: map[string]model.Row{"https://youtu.be/b": {Token: "youtube@b", Source: "youtube", SourceID: "b"}},
		fail: map[string]bool{"https://youtu.be/a": true},
	}
	adapter := &ListSourceAdapter{List: ls, Detail: detail}
	var rows []model.Row
	if err := adapter.Scrape(context.Background(), ScrapeRequest{KnownTokens: map[string]bool{"youtube@a": true}}, func(r model.Row) error {
		rows = append(rows, r)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Token != "youtube@a" || rows[0].URL != "https://youtu.be/a" || rows[0].DownloadKind != "ytdlp" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestListSourceAdapterSkipsBadDetail(t *testing.T) {
	ls := &LegacyList{Src: &fakeListSource{rows: []model.Row{
		{Source: "youtube", SourceID: "a", PageURL: "https://youtu.be/a"},
		{Source: "youtube", SourceID: "b", PageURL: "https://youtu.be/b"},
	}}, Key: "list", Name: "List", ProviderID: "youtube"}
	detail := &fakeDetailer{
		rows: map[string]model.Row{"https://youtu.be/b": {Token: "youtube@b", Source: "youtube", SourceID: "b"}},
		fail: map[string]bool{"https://youtu.be/a": true},
	}
	adapter := &ListSourceAdapter{List: ls, Detail: detail}
	var rows []model.Row
	if err := adapter.Scrape(context.Background(), ScrapeRequest{}, func(r model.Row) error {
		rows = append(rows, r)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Token != "youtube@b" {
		t.Fatalf("rows = %+v", rows)
	}
}
