package store

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestLinkCandidates(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	saved, err := st.UpsertLinkCandidates([]model.LinkCandidate{
		{BatchID: "b1", URL: "https://example.com/1", Title: "one", Status: "pending"},
		{BatchID: "b1", URL: "https://example.com/2", Title: "two", Status: "pending"},
	})
	if err != nil || len(saved) != 2 || saved[0].ID == 0 {
		t.Fatalf("保存候选失败: %+v %v", saved, err)
	}
	saved2, err := st.UpsertLinkCandidates([]model.LinkCandidate{{BatchID: "b2", URL: "https://example.com/1", Title: "one-new", Status: "pending"}})
	if err != nil || len(saved2) != 1 || saved2[0].ID != saved[0].ID {
		t.Fatalf("同 URL 应更新而不是新增: %+v %v", saved2, err)
	}
	list, err := st.ListLinkCandidates()
	if err != nil || len(list) != 2 {
		t.Fatalf("候选列表不对: %+v %v", list, err)
	}
	if err := st.SetLinkCandidateStatus([]int64{saved[0].ID}, "ignored"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetLinkCandidateStatus([]int64{saved[0].ID}, "queued"); err != nil {
		t.Fatal(err)
	}
	if n, err := st.ResetQueuedLinkCandidates(); err != nil || n != 1 {
		t.Fatalf("恢复 queued 候选失败: n=%d err=%v", n, err)
	}
	if err := st.SetLinkCandidateStatus([]int64{saved[0].ID}, "added"); err != nil {
		t.Fatal(err)
	}
	if n, err := st.PruneAddedLinkCandidates("2999-01-01 00:00:00"); err != nil || n != 1 {
		t.Fatalf("清理 added 候选失败: n=%d err=%v", n, err)
	}
	if err := st.DeleteLinkCandidates([]int64{saved[1].ID}); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListLinkCandidates()
	if len(list) != 0 {
		t.Fatalf("收件箱清理不对: %+v", list)
	}
}
