package model

import (
	"strings"
	"testing"
)

func TestMediaUID(t *testing.T) {
	if got := MediaUID("", "", "  youtube@abc  "); got != "youtube@abc" {
		t.Fatalf("legacy token fallback = %q", got)
	}
	a := MediaUID("YouTube", "vid-1", "old@token")
	b := MediaUID("youtube", "vid-1", "new@token")
	if a != b || len(a) != 16 || strings.ContainsAny(a, "\\/:*?\"<>|") {
		t.Fatalf("unstable or unsafe uid: %q vs %q", a, b)
	}
	if c := MediaUID("youtube", "vid-2", "old@token"); c == a {
		t.Fatalf("different source ids should produce different uids: %q", c)
	}
}

func TestRowPtrsValuesAlignWithColumns(t *testing.T) {
	r := Row{Token: "demo@1", Status: "done", Source: "demo", SourceID: "1", Title: "示例"}
	if len(Columns) != len(r.Ptrs()) || len(Columns) != len(r.Values()) {
		t.Fatalf("columns=%d ptrs=%d values=%d", len(Columns), len(r.Ptrs()), len(r.Values()))
	}
	if len(Header) != len(Columns)+1 || Header[len(Header)-1] != "uid" {
		t.Fatalf("header mismatch: %v", Header)
	}
}
