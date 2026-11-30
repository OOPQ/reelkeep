package rank

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func TestDisableMissingSourceCharts(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := New(st)
	if err := svc.EnsureCharts([]model.RankChart{
		{ID: "src-qise-latest", Name: "Qise", Provider: "qise", Engine: "rule", Kind: "latest", SourceID: "qise", ChartKey: "latest", Enabled: true},
		{ID: "src-gone-latest", Name: "Gone", Provider: "gone", Engine: "rule", Kind: "latest", SourceID: "gone", ChartKey: "latest", Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	n, err := svc.DisableMissingSourceCharts([]string{"qise"})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("disabled = %d, want 1", n)
	}
	builtin, ok, err := svc.Chart("src-qise-latest")
	if err != nil || !ok || !builtin.Enabled {
		t.Fatalf("builtin chart = %+v ok=%v err=%v", builtin, ok, err)
	}
	gone, ok, err := svc.Chart("src-gone-latest")
	if err != nil || !ok || gone.Enabled {
		t.Fatalf("missing-source chart = %+v ok=%v err=%v", gone, ok, err)
	}
}
