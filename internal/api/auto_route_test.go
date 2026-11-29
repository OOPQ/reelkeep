package api

import (
	"context"
	"errors"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

type failingSource struct{}

func (failingSource) ID() string             { return "failing" }
func (failingSource) Capabilities() []string { return []string{"scrape"} }
func (failingSource) HealthCheck(context.Context) error {
	return errors.New("down")
}
func (failingSource) Scrape(context.Context, source.ScrapeRequest, func(model.Row) error) error {
	return errors.New("down")
}
func (failingSource) ScrapeURL(context.Context, string) (model.Row, error) {
	return model.Row{}, errors.New("old source failed")
}

func TestLinkPreviewAutoFallsBackToYtDlp(t *testing.T) {
	s, _, ts, _ := newAcceptanceServer(t)
	s.reg.Register("failing", func() source.Source { return failingSource{} })
	s.reg.Register("ytdlp", func() source.Source { return fakeDetail{} })

	_, out := postJSONAccept(t, ts, "/api/linkgrabber/preview", map[string]any{
		"urls": []string{"https://www.youtube.com/watch?v=auto1"}, "source": "failing",
	})
	items, _ := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %v", out)
	}
	item, _ := items[0].(map[string]any)
	if item["ok"] != true || item["source"] != "youtube" {
		t.Fatalf("auto fallback item = %v", item)
	}
}
