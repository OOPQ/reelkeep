package store

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestTokenMediaStates(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertRows([]model.Row{
		{Token: "t1", Status: "new", FilePath: "/media/t1.mp4", FileName: "t1.mp4"},
		{Token: "t2", Status: "new"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveTask(model.DownloadTask{Token: "t2", State: "failed"}); err != nil {
		t.Fatal(err)
	}
	got, err := st.TokenMediaStates([]string{"t1", "t2", "t3", "t1"})
	if err != nil {
		t.Fatal(err)
	}
	if !got["t1"].HasFile || got["t1"].DownloadState != "none" {
		t.Fatalf("t1=%+v", got["t1"])
	}
	if got["t2"].HasFile || got["t2"].DownloadState != "failed" {
		t.Fatalf("t2=%+v", got["t2"])
	}
	if got["t3"].DownloadState != "none" {
		t.Fatalf("t3=%+v", got["t3"])
	}
}
