package api

import (
	"context"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

type apiFakeRankFetcher struct{}

func (apiFakeRankFetcher) Fetch(context.Context, model.RankChart, rankpkg.Request) ([]model.RankEntry, error) {
	return []model.RankEntry{
		{Rank: 1, Token: "youtube@a", Title: "A", PageURL: "https://youtu.be/a"},
		{Rank: 2, Token: "youtube@b", Title: "B", PageURL: "https://youtu.be/b"},
	}, nil
}

func TestChartsAPI(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	svc := rankpkg.New(st)
	svc.Register("fake", apiFakeRankFetcher{})
	if err := svc.EnsureCharts([]model.RankChart{{ID: "fake", Name: "Fake", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	s.SetRank(svc)

	status, out := postJSONAccept(t, ts, "/api/charts/fake/fetch", map[string]any{"limit": 2})
	if status != 200 || out["ok"] != true {
		t.Fatalf("fetch status=%d body=%v", status, out)
	}
	list := getJSON(t, ts, "/api/charts")
	charts, _ := list["charts"].([]any)
	if len(charts) != 1 {
		t.Fatalf("charts = %v", list)
	}
	latest := getJSON(t, ts, "/api/charts/fake/latest")
	if latest["snapshot"] == nil {
		t.Fatalf("latest = %v", latest)
	}
	status, imported := postJSONAccept(t, ts, "/api/charts/fake/import", map[string]any{"limit": 2})
	if status != 200 || imported["added"] != float64(2) {
		t.Fatalf("import status=%d body=%v", status, imported)
	}
	if row, ok, err := st.GetRow("youtube@a"); err != nil || !ok || row.Engine != "ytdlp" {
		t.Fatalf("row=%+v ok=%v err=%v", row, ok, err)
	}

	page := getJSON(t, ts, "/api/charts/fake/latest?offset=1&limit=1")
	entries, _ := page["snapshot"].(map[string]any)["entries"].([]any)
	if len(entries) != 1 || page["total"] != float64(2) {
		t.Fatalf("pagination = %v", page)
	}
	status, inbox := postJSONAccept(t, ts, "/api/charts/fake/inbox", map[string]any{"token": "youtube@b"})
	if status != 200 || inbox["ok"] != true {
		t.Fatalf("inbox status=%d body=%v", status, inbox)
	}
	candidates, err := st.ListLinkCandidates()
	if err != nil || len(candidates) != 1 || candidates[0].Token != "youtube@b" {
		t.Fatalf("candidates=%+v err=%v", candidates, err)
	}

	status, created := postJSONAccept(t, ts, "/api/charts", map[string]any{
		"name": "Custom", "provider": "youtube", "engine": "ytdlp", "kind": "latest",
		"url": "https://www.youtube.com/@YouTube/videos",
	})
	if status != 200 || created["chart"] == nil {
		t.Fatalf("create status=%d body=%v", status, created)
	}
	if status, toggled := postJSONAccept(t, ts, "/api/charts/fake/toggle", map[string]any{"enabled": false}); status != 200 || toggled["chart"] == nil {
		t.Fatalf("toggle status=%d body=%v", status, toggled)
	}
}
