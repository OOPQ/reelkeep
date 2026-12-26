package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/cover"
)

func TestCoverPathUsesUIDAndFallsBackToToken(t *testing.T) {
	paths := config.Paths{Covers: t.TempDir(), Thumbs: t.TempDir()}
	s := &Server{paths: paths}
	s.uids.Store("youtube@a", "uid-a")
	s.covers = cover.NewService(cover.Deps{
		CoversDir:   paths.Covers,
		ThumbsDir:   paths.Thumbs,
		UIDForToken: s.uidForToken,
	})
	if got := filepath.Base(s.coverPath("youtube@a")); got != "uid-a.jpg" {
		t.Fatalf("cover path = %q", got)
	}
	if got := filepath.Base(s.coverPath("old@b")); got != "old@b.jpg" {
		t.Fatalf("legacy cover path = %q", got)
	}
	if err := os.WriteFile(s.coverPath("youtube@a"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	if !s.hasCover("youtube@a") {
		t.Fatal("uid cover should be found")
	}
}
