package download

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/model"
)

func TestProviderMediaPathIndependentOfSource(t *testing.T) {
	m := &Manager{paths: config.Paths{Content: t.TempDir()}}
	task := &Task{M: model.DownloadTask{
		Token: "youtube@abc", Source: "youtube", SourceID: "abc", Mode: "ytdlp",
	}}
	final, _ := m.pathsFor(task)
	if filepath.Dir(final) != m.paths.Content {
		t.Fatalf("provider media should live in media root: %s", final)
	}
	if filepath.Base(final) != model.MediaUID("youtube", "abc", "youtube@abc")+".mp4" {
		t.Fatalf("unexpected file name: %s", final)
	}
}
