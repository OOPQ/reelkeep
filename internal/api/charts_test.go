package api

import (
	"context"
	"encoding/json"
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

func TestInferAutoChartSource(t *testing.T) {
	cases := []struct {
		url      string
		provider string
		engine   string
		period   string
	}{
		{"https://www.bilibili.com/v/popular/rank/all", "bilibili", "bilibili", "all"},
		{"https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=origin", "bilibili", "bilibili", "origin"},
		{"https://www.bilibili.com/video/BV1xx", "ytdlp", "ytdlp", ""},
		{"https://www.youtube.com/playlist?list=PL1", "ytdlp", "ytdlp", ""},
	}
	for _, c := range cases {
		provider, engine, _, period := inferAutoChart("auto", "", "", "", c.url)
		if provider != c.provider || engine != c.engine || period != c.period {
			t.Fatalf("%s => provider=%s engine=%s period=%s", c.url, provider, engine, period)
		}
	}
}

func TestChartProbeDoesNotPersist(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	svc := rankpkg.New(st)
	svc.Register("bilibili", apiFakeRankFetcher{})
	s.SetRank(svc)

	status, out := postJSONAccept(t, ts, "/api/charts/test", map[string]any{
		"name": "Probe", "provider": "fake", "engine": "bilibili", "kind": "numeric",
	})
	if status != 200 || out["ok"] != true {
		t.Fatalf("probe status=%d body=%v", status, out)
	}
	entries, _ := out["entries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("probe entries = %v", out)
	}
	charts, err := st.ListRankCharts()
	if err != nil || len(charts) != 0 {
		t.Fatalf("probe must not save chart: %+v err=%v", charts, err)
	}
	latest, ok, err := st.LatestRankSnapshot("probe")
	if err != nil || ok {
		t.Fatalf("probe must not save snapshot: %+v ok=%v err=%v", latest, ok, err)
	}
}

func TestChartIgnoreAndSkipProcessed(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	svc := rankpkg.New(st)
	svc.Register("fake", apiFakeRankFetcher{})
	if err := svc.EnsureCharts([]model.RankChart{{ID: "ignore", Name: "Ignore", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	s.SetRank(svc)
	if status, out := postJSONAccept(t, ts, "/api/charts/ignore/fetch", map[string]any{"limit": 2}); status != 200 {
		t.Fatalf("fetch status=%d body=%v", status, out)
	}
	if status, out := postJSONAccept(t, ts, "/api/charts/ignore/ignore", map[string]any{"token": "youtube@a"}); status != 200 || out["ignored"] != true {
		t.Fatalf("ignore status=%d body=%v", status, out)
	}
	resp, err := http.Get(ts.URL + "/api/charts/ignore/latest?limit=20")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var latest struct {
		Total         int `json:"total"`
		SnapshotTotal int `json:"snapshotTotal"`
		Snapshot      struct {
			Entries []struct {
				Token string `json:"token"`
			} `json:"entries"`
		} `json:"snapshot"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&latest); err != nil {
		t.Fatal(err)
	}
	if latest.Total != 1 || latest.SnapshotTotal != 2 || len(latest.Snapshot.Entries) != 1 || latest.Snapshot.Entries[0].Token != "youtube@b" {
		t.Fatalf("latest should hide ignored entry: %+v", latest)
	}
	status, out := postJSONAccept(t, ts, "/api/charts/ignore/ingest", map[string]any{"limit": 2, "download": false})
	if status != 200 {
		t.Fatalf("ingest status=%d body=%v", status, out)
	}
	res, _ := out["result"].(map[string]any)
	if res["applied"] != float64(1) || res["skipped"] == float64(0) {
		t.Fatalf("ignored entry was processed again: %v", out)
	}
	if _, ok, _ := st.GetRow("youtube@a"); ok {
		t.Fatal("ignored entry must not be ingested")
	}
	if status, out := postJSONAccept(t, ts, "/api/charts/ignore/ignore", map[string]any{"token": "youtube@a", "undo": true}); status != 200 || out["ignored"] != false {
		t.Fatalf("undo ignore status=%d body=%v", status, out)
	}
}

func TestChartIngestAndAutoMode(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	svc := rankpkg.New(st)
	svc.Register("fake", apiFakeRankFetcher{})
	if err := svc.EnsureCharts([]model.RankChart{{ID: "ingest", Name: "Ingest", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	s.SetRank(svc)
	if status, out := postJSONAccept(t, ts, "/api/charts/ingest/fetch", map[string]any{"limit": 2}); status != 200 {
		t.Fatalf("fetch status=%d body=%v", status, out)
	}
	status, out := postJSONAccept(t, ts, "/api/charts/ingest/ingest", map[string]any{"limit": 2, "download": false})
	if status != 200 || out["ok"] != true {
		t.Fatalf("ingest status=%d body=%v", status, out)
	}
	res, _ := out["result"].(map[string]any)
	if res["applied"] != float64(2) {
		t.Fatalf("ingest result = %v", out)
	}
	if _, ok, err := st.GetRow("youtube@a"); err != nil || !ok {
		t.Fatalf("ingested row a: ok=%v err=%v", ok, err)
	}
	if _, ok, err := st.GetRow("youtube@b"); err != nil || !ok {
		t.Fatalf("ingested row b: ok=%v err=%v", ok, err)
	}
	if status, out := postJSONAccept(t, ts, "/api/charts/ingest/auto", map[string]any{"mode": "inbox"}); status != 200 {
		t.Fatalf("auto status=%d body=%v", status, out)
	}
	chart, ok, err := st.GetRankChart("ingest")
	if err != nil || !ok || chart.AutoMode != "inbox" {
		t.Fatalf("autoMode = %+v err=%v ok=%v", chart, err, ok)
	}
}

func TestChartSoftDeleteAndRestore(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	svc := rankpkg.New(st)
	svc.Register("fake", apiFakeRankFetcher{})
	if err := svc.EnsureCharts([]model.RankChart{{ID: "trash", Name: "Trash", Engine: "fake", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	s.SetRank(svc)
	if status, out := postJSONAccept(t, ts, "/api/charts/trash/fetch", map[string]any{"limit": 2}); status != 200 || out["ok"] != true {
		t.Fatalf("fetch status=%d body=%v", status, out)
	}

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/charts/trash", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("soft delete status=%d", resp.StatusCode)
	}
	if list := getJSON(t, ts, "/api/charts"); containsChart(list, "trash") {
		t.Fatalf("soft-deleted chart should not be in normal list: %v", list)
	}
	deleted := getJSON(t, ts, "/api/charts?includeDeleted=1")
	if !containsChart(deleted, "trash") {
		t.Fatalf("soft-deleted chart should be in includeDeleted list: %v", deleted)
	}

	if status, out := postJSONAccept(t, ts, "/api/charts/trash/restore", nil); status != 200 || out["ok"] != true {
		t.Fatalf("restore status=%d body=%v", status, out)
	}
	restored := getJSON(t, ts, "/api/charts")
	if !containsChart(restored, "trash") {
		t.Fatalf("restored chart should be listed: %v", restored)
	}
	for _, raw := range restored["charts"].([]any) {
		item, _ := raw.(map[string]any)
		ch, _ := item["chart"].(map[string]any)
		if ch["id"] == "trash" && (ch["deleted"] == true || ch["enabled"] == true) {
			t.Fatalf("restored chart should be visible and stopped: %v", ch)
		}
	}

	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/api/charts/trash?purge=1", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("purge status=%d", resp.StatusCode)
	}
	if got := getJSON(t, ts, "/api/charts?includeDeleted=1"); containsChart(got, "trash") {
		t.Fatalf("purged chart should be gone: %v", got)
	}
}

func containsChart(list map[string]any, id string) bool {
	charts, _ := list["charts"].([]any)
	for _, raw := range charts {
		item, _ := raw.(map[string]any)
		chart, _ := item["chart"].(map[string]any)
		if chart["id"] == id {
			return true
		}
	}
	return false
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
