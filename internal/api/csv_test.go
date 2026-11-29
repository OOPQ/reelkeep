package api

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestCSVIncludesUIDAfterLegacyColumns(t *testing.T) {
	row := model.Row{Token: "youtube@abc", Source: "youtube", SourceID: "abc", Title: "A", UID: "uid-1"}
	vals := rowStrings(&row)
	if len(vals) != len(model.Header) {
		t.Fatalf("row cols=%d header=%d", len(vals), len(model.Header))
	}
	if len(model.Header) != len(model.Columns)+1 || model.Header[len(model.Header)-1] != "uid" {
		t.Fatalf("header = %v", model.Header)
	}
	if vals[len(vals)-1] != "uid-1" {
		t.Fatalf("last = %q", vals[len(vals)-1])
	}
}
