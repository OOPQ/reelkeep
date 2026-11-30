package rank

import (
	"context"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

type fakeListSource struct{}

func (fakeListSource) ID() string             { return "native-demo" }
func (fakeListSource) Provider() string       { return "native-demo" }
func (fakeListSource) Capabilities() []string { return []string{"list"} }
func (fakeListSource) HealthCheck(context.Context) error {
	return nil
}
func (fakeListSource) List(_ context.Context, req source.ListRequest) ([]source.ItemRef, error) {
	return []source.ItemRef{
		{Provider: "native-demo", NativeID: "a", PageURL: "https://example.com/a", TitleHint: "A", CoverURL: "https://cdn.example.com/a.jpg", Rank: req.Rank},
	}, nil
}

type fakeLookup struct{}

func (fakeLookup) GetList(string) (source.ListSource, bool) { return fakeListSource{}, true }

func TestListSourceFetcher(t *testing.T) {
	f := &ListSourceFetcher{Reg: fakeLookup{}}
	entries, err := f.Fetch(context.Background(), model.RankChart{
		ID: "src-native-demo-latest", SourceID: "native-demo", ChartKey: "latest",
	}, Request{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Token != "native-demo@a" || entries[0].PageURL != "https://example.com/a" || entries[0].CoverURL != "https://cdn.example.com/a.jpg" {
		t.Fatalf("entries = %+v", entries)
	}
}
