package api

import (
	"context"
	"net/http"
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
	if status != 200 || imported["staged"] != float64(2) {
		t.Fatalf("import status=%d body=%v", status, imported)
	}
	applyAllInbox(t, st, ts)
	if row, ok, err := st.GetRow("youtube@a"); err != nil || !ok || row.Engine != "fake" {
		t.Fatalf("row=%+v ok=%v err=%v", row, ok, err)
	}
	statusResp := getJSON(t, ts, "/api/charts/fake/inbox-status")
	if statuses, _ := statusResp["statuses"].(map[string]any); statuses["youtube@a"] != "added" {
		t.Fatalf("library row should mark chart entry as added: %v", statusResp)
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

	catalog := getJSON(t, ts, "/api/chart-catalog?q=%E5%8A%A8%E7%94%BB")
	if catalog["ok"] != true || len(catalog["items"].([]any)) == 0 {
		t.Fatalf("catalog = %v", catalog)
	}

	status, created := postJSONAccept(t, ts, "/api/charts", map[string]any{
		"name": "Custom", "provider": "youtube", "engine": "ytdlp", "kind": "latest",
		"url": "https://www.youtube.com/@YouTube/videos",
	})
	if status != 200 || created["chart"] == nil {
		t.Fatalf("create status=%d body=%v", status, created)
	}
	customChart, _ := created["chart"].(map[string]any)
	customID, _ := customChart["id"].(string)
	listAfterCreate := getJSON(t, ts, "/api/charts")
	foundPageURL := false
	for _, raw := range listAfterCreate["charts"].([]any) {
		item, _ := raw.(map[string]any)
		chart, _ := item["chart"].(map[string]any)
		if chart["id"] == customID {
			if item["pageUrl"] == "https://www.youtube.com/@YouTube/videos" {
				foundPageURL = true
			}
			break
		}
	}
	if !foundPageURL {
		t.Fatalf("yt-dlp chart should expose pageUrl: %v", listAfterCreate["charts"])
	}
	if status, created := postJSONAccept(t, ts, "/api/charts", map[string]any{
		"id": "src-demo-weekly", "name": "Demo · 周榜", "provider": "demo", "engine": "rule",
		"kind": "latest", "sourceId": "demo", "chartKey": "weekly",
	}); status != 200 || created["chart"] == nil {
		t.Fatalf("create source chart status=%d body=%v", status, created)
	} else if chart, _ := created["chart"].(map[string]any); chart["sourceId"] != "demo" || chart["engine"] != "rule" {
		t.Fatalf("source chart = %v", chart)
	}
	if status, toggled := postJSONAccept(t, ts, "/api/charts/fake/toggle", map[string]any{"enabled": false}); status != 200 || toggled["chart"] == nil {
		t.Fatalf("toggle status=%d body=%v", status, toggled)
	}
	if status, favored := postJSONAccept(t, ts, "/api/charts/fake/favorite", map[string]any{"favorite": true}); status != 200 || favored["chart"] == nil {
		t.Fatalf("favorite status=%d body=%v", status, favored)
	} else if chart, _ := favored["chart"].(map[string]any); chart["favorite"] != true {
		t.Fatalf("favorite chart = %v", chart)
	}
	if status, cleared := postJSONAccept(t, ts, "/api/charts/fake/clear", nil); status != 200 || cleared["ok"] != true {
		t.Fatalf("clear status=%d body=%v", status, cleared)
	}
	if latest := getJSON(t, ts, "/api/charts/fake/latest"); latest["snapshot"] != nil {
		t.Fatalf("snapshot should be cleared: %v", latest)
	}
	if status, renamed := postJSONAccept(t, ts, "/api/charts/fake/rename", map[string]any{"name": "Renamed"}); status != 200 || renamed["ok"] != true {
		t.Fatalf("rename status=%d body=%v", status, renamed)
	}
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/charts/fake?purge=1", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("delete status=%d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	if list := getJSON(t, ts, "/api/charts"); func() bool {
		for _, raw := range list["charts"].([]any) {
			item, _ := raw.(map[string]any)
			chart, _ := item["chart"].(map[string]any)
			if chart["id"] == "fake" {
				return true
			}
		}
		return false
	}() {
		t.Fatalf("deleted chart still listed: %v", list)
	}
}
