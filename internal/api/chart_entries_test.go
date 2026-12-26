package api

import (
	"context"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

type facetRankFetcher struct{}

func (facetRankFetcher) Fetch(context.Context, model.RankChart, rankpkg.Request) ([]model.RankEntry, error) {
	return []model.RankEntry{
		{Rank: 1, Token: "youtube@a", Title: "Alpha", PageURL: "https://youtu.be/a", Score: 10},
		{Rank: 2, Token: "youtube@b", Title: "Bravo", PageURL: "https://youtu.be/b", Score: 20},
		{Rank: 3, Token: "youtube@c", Title: "Charlie", PageURL: "https://youtu.be/c", Score: 30},
		{Rank: 4, Token: "youtube@d", Title: "Delta", PageURL: "https://youtu.be/d", Score: 40},
	}, nil
}

func facetNumber(t *testing.T, facets map[string]any, key string) int {
	t.Helper()
	value, ok := facets[key].(float64)
	if !ok {
		t.Fatalf("facets.%s missing: %v", key, facets)
	}
	return int(value)
}

func facetCount(t *testing.T, facets map[string]any, status string) int {
	t.Helper()
	counts, ok := facets["counts"].(map[string]any)
	if !ok {
		t.Fatalf("facets.counts missing: %v", facets)
	}
	value, ok := counts[status].(float64)
	if !ok {
		return 0
	}
	return int(value)
}

func TestChartEntryFacetsAndFilters(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	svc := rankpkg.New(st)
	svc.Register("facet", facetRankFetcher{})
	if err := svc.EnsureCharts([]model.RankChart{{ID: "facet", Name: "Facet", Engine: "facet", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	s.SetRank(svc)

	if status, out := postJSONAccept(t, ts, "/api/charts/facet/fetch", map[string]any{"limit": 4}); status != 200 || out["ok"] != true {
		t.Fatalf("fetch status=%d body=%v", status, out)
	}
	if status, out := postJSONAccept(t, ts, "/api/charts/facet/ignore", map[string]any{"token": "youtube@b"}); status != 200 || out["ignored"] != true {
		t.Fatalf("ignore status=%d body=%v", status, out)
	}
	if status, out := postJSONAccept(t, ts, "/api/charts/facet/ingest", map[string]any{"token": "youtube@c", "download": false}); status != 200 || out["ok"] != true {
		t.Fatalf("ingest status=%d body=%v", status, out)
	}
	if status, out := postJSONAccept(t, ts, "/api/charts/facet/inbox", map[string]any{"token": "youtube@d"}); status != 200 || out["ok"] != true {
		t.Fatalf("stage status=%d body=%v", status, out)
	}
	// 历史采集箱里残留一个不在最新快照里的 token；它不能出现在任何计数里。
	if _, err := st.UpsertInboxItems([]model.InboxItem{
		{URL: "https://example.com/old", ChartID: "facet", Token: "youtube@old", Status: "ignored"},
	}); err != nil {
		t.Fatal(err)
	}

	all := getJSON(t, ts, "/api/charts/facet/latest?limit=10")
	facets, ok := all["facets"].(map[string]any)
	if !ok {
		t.Fatalf("facets missing: %v", all)
	}
	if got := facetNumber(t, facets, "total"); got != 4 {
		t.Fatalf("facets.total = %d", got)
	}
	if got := facetNumber(t, facets, "matched"); got != 4 {
		t.Fatalf("facets.matched = %d", got)
	}
	if got := facetNumber(t, facets, "visible"); got != 3 {
		t.Fatalf("facets.visible = %d", got)
	}
	if got := facetCount(t, facets, "new"); got != 1 {
		t.Fatalf("new = %d", got)
	}
	if got := facetCount(t, facets, "ignored"); got != 1 {
		t.Fatalf("ignored = %d", got)
	}
	if got := facetCount(t, facets, "added"); got != 1 {
		t.Fatalf("added = %d", got)
	}
	if got := facetCount(t, facets, "pending"); got != 1 {
		t.Fatalf("pending = %d", got)
	}
	if all["total"] != float64(3) || all["snapshotTotal"] != float64(4) {
		t.Fatalf("all pagination = %v", all)
	}
	statuses, _ := all["statuses"].(map[string]any)
	if _, ok := statuses["youtube@b"]; ok {
		t.Fatalf("ignored entry should not be in the default page: %v", statuses)
	}
	if _, ok := statuses["youtube@a"]; ok {
		t.Fatalf("new entries have no status entry: %v", statuses)
	}
	if statuses["youtube@c"] != "added" || statuses["youtube@d"] != "pending" {
		t.Fatalf("page statuses = %v", statuses)
	}

	ignored := getJSON(t, ts, "/api/charts/facet/latest?status=ignored&limit=10")
	if ignored["total"] != float64(1) {
		t.Fatalf("ignored total = %v", ignored)
	}
	ignoredStatuses, _ := ignored["statuses"].(map[string]any)
	if ignoredStatuses["youtube@b"] != "ignored" {
		t.Fatalf("ignored statuses = %v", ignoredStatuses)
	}

	query := getJSON(t, ts, "/api/charts/facet/latest?q=charlie&limit=10")
	if query["total"] != float64(1) {
		t.Fatalf("query total = %v", query)
	}
	queryFacets, _ := query["facets"].(map[string]any)
	if got := facetNumber(t, queryFacets, "matched"); got != 1 {
		t.Fatalf("query matched = %d", got)
	}
	if got := facetCount(t, queryFacets, "added"); got != 1 {
		t.Fatalf("query added = %d", got)
	}

	score := getJSON(t, ts, "/api/charts/facet/latest?minScore=35&limit=10")
	scoreEntries, _ := score["snapshot"].(map[string]any)["entries"].([]any)
	if score["total"] != float64(1) || len(scoreEntries) != 1 {
		t.Fatalf("score filter = %v", score)
	}
	first, _ := scoreEntries[0].(map[string]any)
	if first["token"] != "youtube@d" {
		t.Fatalf("score filter entry = %v", first)
	}

	rankRange := getJSON(t, ts, "/api/charts/facet/latest?rankFrom=2&rankTo=3&limit=10")
	rangeFacets, _ := rankRange["facets"].(map[string]any)
	if rankRange["total"] != float64(1) || facetNumber(t, rangeFacets, "matched") != 2 {
		t.Fatalf("rank range = %v", rankRange)
	}

	statusResp := getJSON(t, ts, "/api/charts/facet/inbox-status")
	if counts, _ := statusResp["counts"].(map[string]any); counts["ignored"] != float64(1) {
		t.Fatalf("inbox-status counts = %v", statusResp)
	}
}
