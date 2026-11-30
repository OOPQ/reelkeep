package source

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

type fakeListSource struct {
	rows []model.Row
}

func (f *fakeListSource) ID() string                        { return "fake" }
func (f *fakeListSource) Capabilities() []string            { return []string{"scrape"} }
func (f *fakeListSource) HealthCheck(context.Context) error { return nil }
func (f *fakeListSource) Scrape(_ context.Context, req ScrapeRequest, emit func(model.Row) error) error {
	for _, r := range f.rows {
		if err := emit(r); err != nil {
			return err
		}
	}
	return nil
}

func TestLegacyList(t *testing.T) {
	src := &fakeListSource{rows: []model.Row{
		{Token: "youtube@abc", Source: "youtube", SourceID: "abc", PageURL: "https://youtu.be/abc", Title: "A", Rank: "weekly", Page: "2"},
		{Token: "legacy", Source: "pektino", SourceID: "9", URL: "https://pektino/9", Title: "B"},
	}}
	ls := &LegacyList{Src: src, Key: "fake", Name: "Fake", ProviderID: "fake", Tier: "legacy", Ranks: []Rank{{Key: "weekly", Label: "周榜"}}}
	refs, err := ls.List(context.Background(), ListRequest{Rank: "weekly", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("refs = %+v", refs)
	}
	if refs[0].Provider != "youtube" || refs[0].NativeID != "abc" || refs[0].Page != 2 {
		t.Fatalf("first ref = %+v", refs[0])
	}
	if refs[1].PageURL != "https://pektino/9" || refs[1].Provider != "pektino" {
		t.Fatalf("second ref = %+v", refs[1])
	}
	info := ls.Info()
	if info.Tier != "legacy" || info.Provider != "fake" || len(info.Ranks) != 1 {
		t.Fatalf("info = %+v", info)
	}
}

func TestRegistryListSourcesAndGetList(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(cfg, []byte(`[
		{"key":"fake","name":"Fake","enabled":true,"capabilities":["scrape"],"ranks":[{"key":"weekly","label":"周榜"}]}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(cfg)
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeListSource{}
	r.Register("fake", func() Source { return src })
	r.RegisterList("fake", func() ListSource {
		return &LegacyList{Src: src, Key: "fake", Name: "Fake", ProviderID: "fake"}
	})
	if _, ok := r.GetList("fake"); !ok {
		t.Fatal("GetList failed")
	}
	infos := r.ListSources()
	if len(infos) != 1 || infos[0].Key != "fake" || infos[0].Tier != "builtin" || infos[0].Origin != "builtin" {
		t.Fatalf("list sources = %+v", infos)
	}
	if got, ok := r.GetList("missing"); ok || got != nil {
		t.Fatal("unexpected list source")
	}
}

func TestRegistryListSourcesIncludesImported(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(cfg, []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.Add(Manifest{
		Key: "demo", Name: "Demo", Enabled: true, Origin: "imported",
		Capabilities: []string{"scrape", "detail"},
		Ranks:        []Rank{{Key: "weekly", Label: "周榜"}},
	}, &fakeListSource{})
	infos := r.ListSources()
	if len(infos) != 1 || infos[0].Key != "demo" || infos[0].Origin != "imported" || len(infos[0].Ranks) != 1 {
		t.Fatalf("imported list sources = %+v", infos)
	}
}

func TestRegistryListSourcesImportedOverridesBuiltin(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(cfg, []byte(`[
		{"key":"demo","name":"Builtin","enabled":true,"capabilities":["scrape"],"ranks":[{"key":"old","label":"旧"}]}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.Add(Manifest{
		Key: "demo", Name: "Imported", Enabled: true, Origin: "imported",
		Capabilities: []string{"scrape"}, Ranks: []Rank{{Key: "new", Label: "新"}},
	}, &fakeListSource{})
	infos := r.ListSources()
	if len(infos) != 1 || infos[0].Name != "Imported" || infos[0].Origin != "imported" ||
		len(infos[0].Ranks) != 1 || infos[0].Ranks[0].Key != "new" {
		t.Fatalf("list sources = %+v", infos)
	}
}

func TestRegistryLegacyListFallback(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(cfg, []byte(`[
		{"key":"legacy","name":"Legacy","enabled":true,"capabilities":["scrape"],"ranks":[{"key":"weekly","label":"周榜"}]}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(cfg)
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeListSource{}
	r.Register("legacy", func() Source { return src })
	ls, ok := r.GetList("legacy")
	if !ok || ls.Provider() != "legacy" {
		t.Fatalf("legacy list = %v %v", ls, ok)
	}
	refs, err := ls.List(context.Background(), ListRequest{})
	if err != nil || len(refs) != 0 {
		t.Fatalf("refs=%v err=%v", refs, err)
	}
}
