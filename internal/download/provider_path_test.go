package download

import (
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
)

func TestProviderMediaPathIndependentOfSource(t *testing.T) {
	m := &Manager{paths: config.Paths{Content: t.TempDir()}}
	task := &Task{M: model.DownloadTask{
		Token: "youtube@abc", Source: "youtube", SourceID: "abc", Mode: "ytdlp", Engine: "ytdlp",
	}}
	final, part := m.pathsFor(task)
	if filepath.Dir(final) != medialayout.WorkDir(m.paths.Content) {
		t.Fatalf("work file should live under media/.work: %s", final)
	}
	if filepath.Base(final) != model.MediaUID("youtube", "abc", "youtube@abc")+".mp4" {
		t.Fatalf("unexpected work file name: %s", final)
	}
	if part != final+".part" {
		t.Fatalf("unexpected part path: %s", part)
	}
	// 引擎只影响获取方式：发布后的成品始终是扁平的 <source>@<uid>.mp4。
	pub := m.publishPath(task)
	want := filepath.Join(m.paths.Content, "youtube@"+model.MediaUID("youtube", "abc", "youtube@abc")+".mp4")
	if pub != want {
		t.Fatalf("publish path = %s, want %s", pub, want)
	}
}

func TestPublishNameKeepsSinglePrefix(t *testing.T) {
	m := &Manager{paths: config.Paths{Content: t.TempDir()}}
	task := &Task{M: model.DownloadTask{Token: "demo@42", Source: "demo", SourceID: "42", Name: "demo@My Show.mp4"}}
	if got := filepath.Base(m.publishPath(task)); got != "demo@My Show.mp4" {
		t.Fatalf("publish name = %q", got)
	}
}
