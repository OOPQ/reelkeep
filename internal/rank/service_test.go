package rank

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

type fakeFetcher struct {
	entries []model.RankEntry
}

func (f fakeFetcher) Fetch(context.Context, model.RankChart, Request) ([]model.RankEntry, error) {
	return f.entries, nil
}

func TestServiceFetchRange(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	svc.Register("fake", fakeFetcher{entries: []model.RankEntry{
		{Rank: 1, Token: "youtube@a", Title: "A"},
		{Rank: 2, Token: "youtube@b", Title: "B"},
		{Rank: 3, Token: "youtube@c", Title: "C"},
	}})
	if err := svc.EnsureCharts([]model.RankChart{{ID: "range-chart", Name: "Range", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	snap, _, err := svc.Fetch(context.Background(), "range-chart", Request{Skip: 1, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 2 || snap.Entries[0].Token != "youtube@b" || snap.Entries[0].Rank != 2 || snap.Entries[1].Rank != 3 {
		t.Fatalf("range entries = %+v", snap.Entries)
	}
	if _, _, err := svc.Fetch(context.Background(), "range-chart", Request{Skip: 1, Limit: 500}); err == nil {
		t.Fatal("skip+limit 超过 500 应报错")
	}
}

func TestServiceIncrementalTrim(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	svc.Register("fake", fakeFetcher{entries: []model.RankEntry{
		{Rank: 1, Token: "youtube@new", Title: "New"},
		{Rank: 2, Token: "youtube@old1", Title: "Old 1"},
		{Rank: 3, Token: "youtube@old2", Title: "Old 2"},
		{Rank: 4, Token: "youtube@tail", Title: "Tail"},
	}})
	if err := svc.EnsureCharts([]model.RankChart{{ID: "incremental", Name: "Incremental", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{"youtube@old1": true, "youtube@old2": true}
	snap, _, err := svc.Fetch(context.Background(), "incremental", Request{
		Limit: 4, Incremental: true, KnownTokens: known, StopAfter: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 1 || snap.Entries[0].Token != "youtube@new" {
		t.Fatalf("incremental entries = %+v", snap.Entries)
	}
}

func TestServiceFavoriteChart(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	if err := svc.EnsureCharts([]model.RankChart{{ID: "fav", Name: "Fav", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	c, ok, err := svc.SetFavorite("fav", true)
	if err != nil || !ok || !c.Favorite {
		t.Fatalf("favorite = %+v ok=%v err=%v", c, ok, err)
	}
	got, ok, err := svc.Chart("fav")
	if err != nil || !ok || !got.Favorite {
		t.Fatalf("stored favorite = %+v ok=%v err=%v", got, ok, err)
	}
	if err := svc.EnsureCharts([]model.RankChart{{ID: "fav", Name: "Fav 2", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	got, _, _ = svc.Chart("fav")
	if !got.Favorite || got.Name != "Fav 2" {
		t.Fatalf("favorite should survive sync: %+v", got)
	}
}

func TestServiceSnapshotAndDiff(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	svc.Register("fake", fakeFetcher{entries: []model.RankEntry{
		{Rank: 2, Token: "youtube@b", Title: "B", CoverURL: "https://img/b.jpg"},
		{Rank: 1, Token: "youtube@a", Title: "A", CoverURL: "https://img/a.jpg"},
	}})
	chart := model.RankChart{ID: "fake-chart", Name: "Fake", Engine: "fake", Enabled: true}
	if err := svc.EnsureCharts([]model.RankChart{chart}); err != nil {
		t.Fatal(err)
	}
	snap, unchanged, err := svc.Fetch(context.Background(), "fake-chart", Request{})
	if err != nil || unchanged || len(snap.Entries) != 2 {
		t.Fatalf("snap=%+v unchanged=%v err=%v", snap, unchanged, err)
	}
	if snap.Entries[0].Token != "youtube@a" || snap.Entries[0].Rank != 1 || snap.Entries[0].UID == "" {
		t.Fatalf("normalized entries = %+v", snap.Entries)
	}
	if snap.Entries[0].CoverURL != "https://img/a.jpg" {
		t.Fatalf("cover not persisted: %+v", snap.Entries[0])
	}
	stored, ok, err := svc.Latest("fake-chart")
	if err != nil || !ok || stored.Entries[0].CoverURL != "https://img/a.jpg" {
		t.Fatalf("stored cover = %+v ok=%v err=%v", stored.Entries, ok, err)
	}

	svc.Register("fake", fakeFetcher{entries: []model.RankEntry{
		{Rank: 1, Token: "youtube@b", Title: "B"},
		{Rank: 2, Token: "youtube@c", Title: "C"},
	}})
	next, unchanged, err := svc.Fetch(context.Background(), "fake-chart", Request{})
	if err != nil || unchanged {
		t.Fatalf("second fetch unchanged=%v err=%v", unchanged, err)
	}
	diff, err := svc.Diff("fake-chart", snap.ID, next.ID)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, e := range diff.Entries {
		status[e.Token] = e.Status
	}
	if status["youtube@b"] != "up" || status["youtube@c"] != "new" || status["youtube@a"] != "out" {
		t.Fatalf("diff = %+v", diff.Entries)
	}

	if ok, err := svc.Delete("fake-chart", false); err != nil || !ok {
		t.Fatalf("delete ok=%v err=%v", ok, err)
	}
	if err := svc.EnsureCharts([]model.RankChart{chart}); err != nil {
		t.Fatal(err)
	}
	charts, err := svc.ListCharts()
	if err != nil || len(charts) != 0 {
		t.Fatalf("deleted chart restored: %+v err=%v", charts, err)
	}
}

func TestBilibiliFetcher(t *testing.T) {
	body := `{"code":0,"data":{"list":[{"aid":1,"bvid":"BV1xx","title":"A","pic":"http://i0.hdslb.com/a.jpg","stat":{"view":123},"owner":{"name":"up"}}]}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") == "" {
			t.Error("missing referer")
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	f := NewBilibiliFetcher()
	f.client = srv.Client()
	entries, err := f.Fetch(context.Background(), model.RankChart{
		ID: "b", Engine: "bilibili", URLTemplate: srv.URL + "?rid=0&type=all",
	}, Request{})
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%+v err=%v", entries, err)
	}
	if entries[0].Token != "bilibili@BV1xx" || entries[0].Score != 123 || entries[0].PageURL == "" || entries[0].CoverURL != "https://i0.hdslb.com/a.jpg" {
		t.Fatalf("entry = %+v", entries[0])
	}
}
