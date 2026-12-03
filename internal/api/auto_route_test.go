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

// legacyYtDlp 模拟命中已移除 OpenLoad 分支的 yt-dlp。
type legacyYtDlp struct{}

func (legacyYtDlp) ID() string             { return "ytdlp" }
func (legacyYtDlp) Capabilities() []string { return []string{"scrape"} }
func (legacyYtDlp) HealthCheck(context.Context) error {
	return nil
}
func (legacyYtDlp) Scrape(context.Context, source.ScrapeRequest, func(model.Row) error) error {
	return errors.New("not supported")
}
func (legacyYtDlp) ScrapeURL(context.Context, string) (model.Row, error) {
	return model.Row{}, errors.New("ERROR: PhantomJS not found")
}

// webFallback 仅用于检测未知 auto 容器，不应被已知内置源直接回退。
type webFallback struct{}

func (webFallback) ID() string             { return "web" }
func (webFallback) Capabilities() []string { return []string{"scrape", "download"} }
func (webFallback) HealthCheck(context.Context) error {
	return nil
}
func (webFallback) Scrape(context.Context, source.ScrapeRequest, func(model.Row) error) error {
	return errors.New("not supported")
}
func (webFallback) ScrapeURL(context.Context, string) (model.Row, error) {
	return model.Row{Token: "web@test", Source: "web", Site: "web", URL: "https://cdn.example/video.mp4", DownloadKind: "http"}, nil
}

func TestBuiltInFailureDoesNotUseGenericWebAsAdFallback(t *testing.T) {
	s, _, _, _ := newAcceptanceServer(t)
	s.reg.Register("failing", func() source.Source { return failingSource{} })
	s.reg.Register("ytdlp", func() source.Source { return legacyYtDlp{} })
	s.reg.Register("web", func() source.Source { return webFallback{} })

	rows, _, usedFallback, err := s.scrapeTarget(context.Background(), linkTarget{
		URL: "https://example.com/watch/1", Source: "failing", Src: failingSource{},
	})
	if err == nil || len(rows) != 0 || usedFallback {
		t.Fatalf("已知源失败后不应直接使用通用网页广告兜底: rows=%v fallback=%v err=%v", rows, usedFallback, err)
	}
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
