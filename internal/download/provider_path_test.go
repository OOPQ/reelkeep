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
		Token: "youtube@abc", Source: "youtube", SourceID: "abc", Mode: "ytdlp", Engine: "ytdlp",
	}}
	final, _ := m.pathsFor(task)
	if filepath.Dir(final) != filepath.Join(m.paths.Content, "ytdlp", "youtube") {
		t.Fatalf("provider media should live under engine/provider: %s", final)
	}
	if filepath.Base(final) != model.MediaUID("youtube", "abc", "youtube@abc")+".mp4" {
		t.Fatalf("unexpected file name: %s", final)
	}
}
