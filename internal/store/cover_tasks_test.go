package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCoverTasksLifecycle(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.EnsureCoverTask("a", "https://example.com/a.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureCoverTask("a", "https://example.com/a2.jpg"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	tasks, err := st.ClaimCoverTasks(now, 3)
	if err != nil || len(tasks) != 1 || tasks[0].URL != "https://example.com/a2.jpg" {
		t.Fatalf("claim 不对: %+v %v", tasks, err)
	}
	if pending, failed, err := st.CoverTaskCounts(); err != nil || pending != 1 || failed != 0 {
		t.Fatalf("计数不对: %d %d %v", pending, failed, err)
	}
	if err := st.FinishCoverTask("a", "failed", 5, "", "boom"); err != nil {
		t.Fatal(err)
	}
	if pending, failed, _ := st.CoverTaskCounts(); pending != 0 || failed != 1 {
		t.Fatalf("失败计数不对: %d %d", pending, failed)
	}
	if err := st.EnsureCoverTask("b", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.ResetCoverTasksProcessing(); err != nil {
		t.Fatal(err)
	}
}

func TestCoverTaskNewArrivalsGoFirst(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	// 一条历史积压任务：next_at 在 1 分钟前。
	if err := st.EnsureCoverTask("old", "https://example.com/old.jpg"); err != nil {
		t.Fatal(err)
	}
	past := now.Add(-time.Minute).Format("2006-01-02 15:04:05")
	if err := st.FinishCoverTask("old", "pending", 1, past, "boom"); err != nil {
		t.Fatal(err)
	}
	// 新抓到的条目应该排到积压任务前面。
	if err := st.EnsureCoverTask("new", "https://example.com/new.jpg"); err != nil {
		t.Fatal(err)
	}
	tasks, err := st.ClaimCoverTasks(now.Format("2006-01-02 15:04:05"), 1)
	if err != nil || len(tasks) != 1 || tasks[0].Token != "new" {
		t.Fatalf("新任务应优先出封面: %+v %v", tasks, err)
	}
}
