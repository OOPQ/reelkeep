package source

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestScrapeReportAggregatesEmptyFields(t *testing.T) {
	var r ScrapeReport
	r.AddPage(2)
	r.ObserveList(model.Row{Title: "t", URL: "u", CoverURL: "c", PageURL: "p"})
	r.ObserveList(model.Row{Title: "t2"})
	r.ObserveDetail(model.Row{Title: "t", URL: "u", CoverURL: "c", PageURL: "p", Duration: "01:00"})
	snap := r.Snapshot()
	if snap["pages"] != 1 || snap["listRows"] != 2 || snap["detailRows"] != 1 {
		t.Fatalf("snapshot = %+v", snap)
	}
	empty, _ := snap["emptyFields"].(map[string]int)
	if empty["list.url"] != 1 || empty["list.cover"] != 1 || empty["list.pageUrl"] != 1 || empty["list.duration"] != 2 {
		t.Fatalf("emptyFields = %+v", empty)
	}
	if got := r.EmptyFields(); len(got) == 0 || got[0] != "list.duration" {
		t.Fatalf("EmptyFields = %v", got)
	}
}
