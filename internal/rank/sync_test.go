package rank

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/store"
)

func TestSyncSourceChartsLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	ranks := []source.Rank{{Key: "latest", Label: "最新"}, {Key: "weekly", Label: "周榜"}}
	if err := svc.SyncSourceCharts("demo", "Demo", "demo", ranks); err != nil {
		t.Fatal(err)
	}
	charts, err := svc.ListCharts()
	if err != nil {
		t.Fatal(err)
	}
	if len(charts) != 2 || !charts[0].Chart.Enabled || charts[0].Chart.SourceID != "demo" {
		t.Fatalf("charts = %+v", charts)
	}
	if charts[0].Chart.Engine != "rule" {
		t.Fatalf("source chart engine = %q", charts[0].Chart.Engine)
	}
	// 用户启用其中一个；第二次同步必须保留启用状态。
	if _, ok, err := svc.SetEnabled("src-demo-latest", true); err != nil || !ok {
		t.Fatalf("enable: ok=%v err=%v", ok, err)
	}
	if err := svc.SyncSourceCharts("demo", "Demo 2", "demo", ranks[:1]); err != nil {
		t.Fatal(err)
	}
	chart, ok, err := svc.Chart("src-demo-latest")
	if err != nil || !ok || !chart.Enabled || chart.Name != "Demo 2 · 最新" {
		t.Fatalf("chart = %+v ok=%v err=%v", chart, ok, err)
	}
	old, ok, err := svc.Chart("src-demo-weekly")
	if err != nil || !ok || !old.Hidden {
		t.Fatalf("removed rank should be hidden: %+v ok=%v err=%v", old, ok, err)
	}
}

func TestSyncSourceChartsDoesNotRestoreDeletedChart(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	ranks := []source.Rank{{Key: "latest", Label: "最新"}}
	if err := svc.SyncSourceCharts("demo", "Demo", "demo", ranks); err != nil {
		t.Fatal(err)
	}
	if ok, err := svc.Delete("src-demo-latest", false); err != nil || !ok {
		t.Fatalf("delete: ok=%v err=%v", ok, err)
	}
	if err := svc.SyncSourceCharts("demo", "Demo", "demo", ranks); err != nil {
		t.Fatal(err)
	}
	chart, ok, err := svc.Chart("src-demo-latest")
	if err != nil || !ok || !chart.Hidden {
		t.Fatalf("deleted chart should stay hidden: %+v ok=%v err=%v", chart, ok, err)
	}
}

func TestSyncSourceChartsRestoresHiddenSource(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	ranks := []source.Rank{{Key: "latest", Label: "最新"}}
	if err := svc.SyncSourceCharts("demo", "Demo", "demo", ranks); err != nil {
		t.Fatal(err)
	}
	if err := svc.HideSourceCharts("demo"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SyncSourceCharts("demo", "Demo", "demo", ranks); err != nil {
		t.Fatal(err)
	}
	chart, ok, err := svc.Chart("src-demo-latest")
	if err != nil || !ok || chart.Hidden {
		t.Fatalf("source chart should be restored: %+v ok=%v err=%v", chart, ok, err)
	}
}

func TestSyncListSourcesUnifiesListURLAndRanks(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	err = svc.SyncListSources([]source.ListSourceInfo{
		{Key: "list", Name: "List", Provider: "youtube", ListURL: "https://example.com/list"},
		{Key: "demo", Name: "Demo", Provider: "demo", Ranks: []source.Rank{{Key: "weekly", Label: "周榜"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := svc.Chart("ytdlp-list"); err != nil || !ok {
		t.Fatalf("ytdlp chart missing: ok=%v err=%v", ok, err)
	}
	if c, ok, err := svc.Chart("src-demo-weekly"); err != nil || !ok || c.Engine != "rule" {
		t.Fatalf("source chart missing: %+v ok=%v err=%v", c, ok, err)
	}
}
