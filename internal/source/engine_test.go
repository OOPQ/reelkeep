package source

import (
	"context"
	"errors"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

type resolveOnly struct {
	spec DownloadSpec
	err  error
}

func (r *resolveOnly) ID() string             { return "resolve-only" }
func (r *resolveOnly) Capabilities() []string { return []string{"download"} }
func (r *resolveOnly) Scrape(context.Context, ScrapeRequest, func(model.Row) error) error {
	return errors.New("not supported")
}
func (r *resolveOnly) HealthCheck(context.Context) error { return nil }
func (r *resolveOnly) Resolve(context.Context, model.Row) (DownloadSpec, error) {
	return r.spec, r.err
}

type singleURL struct{ row model.Row }

func (s *singleURL) ID() string             { return "single" }
func (s *singleURL) Capabilities() []string { return []string{"scrape"} }
func (s *singleURL) Scrape(context.Context, ScrapeRequest, func(model.Row) error) error {
	return errors.New("not supported")
}
func (s *singleURL) HealthCheck(context.Context) error { return nil }
func (s *singleURL) ScrapeURL(context.Context, string) (model.Row, error) {
	return s.row, nil
}

type playlistURL struct {
	singleURL
	supported bool
	rows      []model.Row
}

func (p *playlistURL) ScrapePlaylist(context.Context, string) ([]model.Row, string, error) {
	return p.rows, "list-name", nil
}
func (p *playlistURL) SupportsPlaylist() bool { return p.supported }

func TestNormalizeModeEngineQuality(t *testing.T) {
	cases := map[string]string{
		"":        ModeHTTP,
		" HTTP ":  ModeHTTP,
		"hls":     ModeHLS,
		"ytdlp":   ModeYTDLP,
		"unknown": ModeHTTP,
	}
	for in, want := range cases {
		if got := NormalizeMode(in); got != want {
			t.Fatalf("NormalizeMode(%q)=%q want %q", in, got, want)
		}
	}
	if NormalizeEngine("AUTO") != "" || NormalizeEngine("native") != EngineNative || NormalizeEngine("ytdlp") != EngineYTDLP {
		t.Fatal("NormalizeEngine mismatch")
	}
	if EngineForMode(ModeYTDLP) != EngineYTDLP || EngineForMode(ModeHLS) != EngineNative {
		t.Fatal("EngineForMode mismatch")
	}
	if NormalizeQuality("") != QualityBest || NormalizeQuality("720") != Quality720 || NormalizeQuality("4k") != "" {
		t.Fatal("NormalizeQuality mismatch")
	}
	if ValidQuality("4k") || !ValidQuality("1080") {
		t.Fatal("ValidQuality mismatch")
	}
}

func TestRegistryResolveDownloadFromRow(t *testing.T) {
	reg := EmptyRegistry()
	row := model.Row{
		Source:          "ghost",
		URL:             "https://cdn.example.com/a.mp4",
		PageURL:         "https://example.com/v/1",
		DownloadKind:    "hls",
		DownloadHeaders: `{"Referer":"https://example.com/"}`,
	}
	spec, err := reg.ResolveDownload(context.Background(), row)
	if err != nil {
		t.Fatal(err)
	}
	if spec.URL != row.URL || spec.Mode != ModeHLS || spec.Engine != EngineNative {
		t.Fatalf("unexpected spec: %+v", spec)
	}
	if spec.PageURL != row.PageURL || spec.Headers["Referer"] != "https://example.com/" {
		t.Fatalf("row fields not carried over: %+v", spec)
	}
}

func TestRegistryResolveDownloadUsesResolverAndManifestAuth(t *testing.T) {
	reg := EmptyRegistry()
	reg.Add(Manifest{Key: "fake", AuthType: "cookie"}, &resolveOnly{
		spec: DownloadSpec{URL: "https://cdn.example.com/v.mp4", Mode: "http"},
	})
	spec, err := reg.ResolveDownload(context.Background(), model.Row{Source: "fake", URL: "https://example.com/old"})
	if err != nil {
		t.Fatal(err)
	}
	if spec.URL != "https://cdn.example.com/v.mp4" || !spec.UseAuth || spec.Engine != EngineNative {
		t.Fatalf("unexpected spec: %+v", spec)
	}
}

func TestRegistryResolveDownloadYtdlpFallback(t *testing.T) {
	reg := EmptyRegistry()
	reg.Register("ytdlp", func() Source {
		return &resolveOnly{spec: DownloadSpec{URL: "https://www.youtube.com/watch?v=1", Mode: ModeYTDLP, Engine: EngineYTDLP}}
	})
	spec, err := reg.ResolveDownload(context.Background(), model.Row{
		Source: "youtube", URL: "https://www.youtube.com/watch?v=1", DownloadKind: ModeYTDLP,
	})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Engine != EngineYTDLP || spec.Mode != ModeYTDLP {
		t.Fatalf("unexpected spec: %+v", spec)
	}
}

func TestRegistryResolveDownloadPropagatesError(t *testing.T) {
	reg := EmptyRegistry()
	reg.Register("fake", func() Source { return &resolveOnly{err: errors.New("boom")} })
	if _, err := reg.ResolveDownload(context.Background(), model.Row{Source: "fake"}); err == nil {
		t.Fatal("want error")
	}
}

func TestRegistryAliasResolvesMergedSource(t *testing.T) {
	reg := EmptyRegistry()
	reg.Add(Manifest{Key: "qise"}, &resolveOnly{spec: DownloadSpec{URL: "https://cdn.example.com/a.mp4", Mode: "http"}})
	reg.RegisterAlias("qise-video", "qise")

	src, ok := reg.Get("qise-video")
	if !ok || src.ID() != "resolve-only" {
		t.Fatalf("alias Get 失败: %v %v", src, ok)
	}
	m, ok := reg.Manifest("qise-video")
	if !ok || m.Key != "qise" {
		t.Fatalf("alias Manifest 失败: %+v %v", m, ok)
	}
	aliases := reg.Aliases()
	if aliases["qise-video"] != "qise" {
		t.Fatalf("Aliases = %v", aliases)
	}
	aliases["qise-video"] = "tampered"
	if reg.Aliases()["qise-video"] != "qise" {
		t.Fatal("Aliases 应返回副本")
	}
	// 别名不进入 UI 列表。
	for _, item := range reg.ListSources() {
		if item.Key == "qise-video" {
			t.Fatal("alias 不应出现在 ListSources")
		}
	}
}

func TestScrapeOneChoosesPlaylistOrSingle(t *testing.T) {
	ctx := context.Background()
	single := &singleURL{row: model.Row{Token: "single@1"}}
	rows, playlist, err := ScrapeOne(ctx, single, "https://example.com/v/1")
	if err != nil || playlist != "" || len(rows) != 1 || rows[0].Token != "single@1" {
		t.Fatalf("single scrape mismatch: rows=%v playlist=%q err=%v", rows, playlist, err)
	}

	list := &playlistURL{rows: []model.Row{{Token: "p@1"}}, supported: true}
	rows, playlist, err = ScrapeOne(ctx, list, "https://example.com/list")
	if err != nil || playlist != "list-name" || len(rows) != 1 {
		t.Fatalf("playlist scrape mismatch: rows=%v playlist=%q err=%v", rows, playlist, err)
	}

	noList := &playlistURL{singleURL: singleURL{row: model.Row{Token: "n@1"}}, supported: false}
	rows, _, err = ScrapeOne(ctx, noList, "https://example.com/v/1")
	if err != nil || len(rows) != 1 || rows[0].Token != "n@1" {
		t.Fatalf("unsupported playlist should fall back to single: rows=%v err=%v", rows, err)
	}
}
