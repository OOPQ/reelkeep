package backup

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func TestCreateListAndAuto(t *testing.T) {
	paths := config.ForRoot(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(paths.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertRows([]model.Row{{Token: "a", Title: "backup"}}); err != nil {
		t.Fatal(err)
	}
	info, err := Create(paths, st, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name == "" || info.Size == 0 || filepath.Dir(info.Path) != Dir(paths) {
		t.Fatalf("备份信息不对: %+v", info)
	}
	if got := List(paths); len(got) != 1 || got[0].Name != info.Name {
		t.Fatalf("备份列表不对: %+v", got)
	}
	if _, made, err := Auto(paths, st); err != nil || made {
		t.Fatalf("24 小时内不应重复自动备份: made=%v err=%v", made, err)
	}
}
