package store

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestPruneRankSnapshotsKeepsLatestAndAnchors(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	// 按时间从旧到新写入，保证自增 id 与抓取时间同序（生产数据也是这个顺序）。
	for i := 149; i >= 0; i-- {
		captured := now.Add(-time.Duration(i) * time.Minute).Format("2006-01-02 15:04:05")
		if _, err := st.SaveRankSnapshot(model.RankSnapshot{
			ChartID: "chart-a", CapturedAt: captured, Status: "ok", Total: 1,
			Entries: []model.RankEntry{{Rank: 1, Token: fmt.Sprintf("t%d", i)}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	deleted, err := st.PruneRankSnapshots("chart-a", SnapshotRetention{
		KeepLatest: 100, KeepFailedDays: 30, KeepDailyDays: 1, KeepWeeklyDays: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 48 {
		t.Fatalf("deleted = %d, want 48", deleted)
	}
	var snapshots, entries int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM rank_snapshots WHERE chart_id='chart-a'`).Scan(&snapshots); err != nil {
		t.Fatal(err)
	}
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM rank_entries`).Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if snapshots != 102 || entries != 102 {
		t.Fatalf("snapshots=%d entries=%d, want 102/102", snapshots, entries)
	}
	latest, ok, err := st.LatestRankSnapshot("chart-a")
	if err != nil || !ok {
		t.Fatalf("latest: %v %v", ok, err)
	}
	if latest.Entries[0].Token != "t0" {
		t.Fatalf("latest entry = %q", latest.Entries[0].Token)
	}
}

func TestPruneRankSnapshotsRemovesOldFailed(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	old := time.Now().AddDate(0, 0, -60).Format("2006-01-02 15:04:05")
	recent := time.Now().Format("2006-01-02 15:04:05")
	for _, captured := range []string{old, recent} {
		if _, err := st.SaveRankSnapshot(model.RankSnapshot{
			ChartID: "chart-b", CapturedAt: captured, Status: "failed", Error: "boom",
			Entries: []model.RankEntry{{Rank: 1, Token: captured}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.PruneRankSnapshots("chart-b", SnapshotRetention{
		KeepLatest: 1, KeepFailedDays: 30, KeepDailyDays: 1, KeepWeeklyDays: 1,
	}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM rank_snapshots WHERE chart_id='chart-b'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("snapshots = %d, want 1", n)
	}
}

func TestPruneAllRankSnapshots(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, chart := range []string{"a", "b"} {
		for i := 0; i < 120; i++ {
			if _, err := st.SaveRankSnapshot(model.RankSnapshot{
				ChartID: chart, CapturedAt: time.Now().Format("2006-01-02 15:04:05"),
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	deleted, err := st.PruneAllRankSnapshots(SnapshotRetention{
		KeepLatest: 100, KeepFailedDays: 30, KeepDailyDays: 1, KeepWeeklyDays: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 36 {
		t.Fatalf("deleted = %d, want 36", deleted)
	}
}
