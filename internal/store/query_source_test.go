package store

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestQueryRowsSourceKeys(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertRows([]model.Row{
		{Token: "qise@1", Status: "new", Source: "qise"},
		{Token: "qise-video@1", Status: "new", Source: "qise-video"},
		{Token: "other@1", Status: "new", Source: "other"},
		{Token: "local@1", Status: "new", Source: "local"},
		{Token: "empty@1", Status: "new", Source: ""},
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		q    RowQuery
		want int
	}{
		{"canonical", RowQuery{SourceKeys: []string{"qise", "qise-video"}, Limit: 50}, 2},
		{"alias only", RowQuery{SourceKeys: []string{"qise-video"}, Limit: 50}, 1},
		{"other exact", RowQuery{SourceKeys: []string{"other"}, Limit: 50}, 1},
		{"local exact", RowQuery{SourceKeys: []string{"local"}, Limit: 50}, 1},
		{"unknown empty", RowQuery{SourceKeys: []string{""}, Limit: 50}, 1},
		{"source fallback", RowQuery{Source: "QISE", Limit: 50}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, total, err := st.QueryRows(tc.q)
			if err != nil {
				t.Fatal(err)
			}
			if total != tc.want || len(rows) != tc.want {
				t.Fatalf("total=%d rows=%d want %d", total, len(rows), tc.want)
			}
		})
	}
}
