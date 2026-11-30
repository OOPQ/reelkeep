package api

import (
	"context"
	"net/url"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

type fakeList struct{}

func (fakeList) ID() string                        { return "fake-list" }
func (fakeList) Provider() string                  { return "youtube" }
func (fakeList) Capabilities() []string            { return []string{"list"} }
func (fakeList) HealthCheck(context.Context) error { return nil }
func (fakeList) List(context.Context, source.ListRequest) ([]source.ItemRef, error) {
	return []source.ItemRef{
		{Provider: "youtube", NativeID: "a", PageURL: "https://www.youtube.com/watch?v=a", TitleHint: "A", Rank: "weekly", Page: 1},
		{Provider: "youtube", NativeID: "b", PageURL: "https://www.youtube.com/watch?v=b", TitleHint: "B", Rank: "weekly", Page: 1},
	}, nil
}

type fakeDetail struct {
	mediaBase string
}

func (fakeDetail) ID() string                        { return "ytdlp" }
func (fakeDetail) Capabilities() []string            { return []string{"scrape"} }
func (fakeDetail) HealthCheck(context.Context) error { return nil }
func (fakeDetail) Scrape(context.Context, source.ScrapeRequest, func(model.Row) error) error {
	return nil
}
func (f fakeDetail) ScrapeURL(_ context.Context, rawURL string) (model.Row, error) {
	u, _ := url.Parse(rawURL)
	id := u.Query().Get("v")
	if id == "" {
		id = "unknown"
	}
	mediaURL := "https://cdn.example/" + id + ".mp4"
	if f.mediaBase != "" {
		mediaURL = f.mediaBase + "/" + id + ".mp4"
	}
	return model.Row{
		Token: "youtube@" + id, Source: "youtube", SourceID: id,
		Engine: "ytdlp", Origin: "provider",
		Title: "Video " + id, URL: mediaURL, PageURL: rawURL,
	}, nil
}

func TestListSourceScrapePipeline(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	s.reg.RegisterList("fake-list", func() source.ListSource { return fakeList{} })
	s.reg.Register("ytdlp", func() source.Source { return fakeDetail{} })

	status, out := postJSONAccept(t, ts, "/api/scrape", map[string]any{
		"listSource": "fake-list", "rank": "weekly", "limit": 2,
	})
	if status != 200 || out["ok"] != true {
		t.Fatalf("status=%d body=%v", status, out)
	}
	waitJob(t, s)
	applyAllInbox(t, st, ts)

	for _, id := range []string{"a", "b"} {
		row, ok, err := st.GetRow("youtube@" + id)
		if err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", id, ok, err)
		}
		if row.Source != "youtube" || row.SourceID != id || row.Rank != "weekly" || row.Page != "1" {
			t.Fatalf("%s row = %+v", id, row)
		}
	}
}
