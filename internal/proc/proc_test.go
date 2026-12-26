package proc

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFindFFmpegExplicitAndFFprobeSibling(t *testing.T) {
	dir := t.TempDir()
	name := "ffmpeg"
	probe := "ffprobe"
	if runtime.GOOS == "windows" {
		name += ".exe"
		probe += ".exe"
	}
	ffmpeg := filepath.Join(dir, name)
	ffprobe := filepath.Join(dir, probe)
	for _, p := range []string{ffmpeg, ffprobe} {
		if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := FindFFmpeg(ffmpeg); got != ffmpeg {
		t.Fatalf("FindFFmpeg explicit = %q, want %q", got, ffmpeg)
	}
	if got := FindFFprobe(ffmpeg); got != ffprobe {
		t.Fatalf("FindFFprobe sibling = %q, want %q", got, ffprobe)
	}
}

func TestFileLockWriteDataAndRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proc.lock")
	lock, err := LockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.WriteData("busy"); err != nil {
		t.Fatal(err)
	}
	if _, err := LockFile(path); err != ErrLocked {
		t.Fatalf("second lock = %v, want ErrLocked", err)
	}
	if got := lock.WriteData("done"); got != nil {
		t.Fatal(got)
	}
	lock.Release()
	// 释放后可以重新加锁
	again, err := LockFile(path)
	if err != nil {
		t.Fatalf("relock after release: %v", err)
	}
	again.Release()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "done" {
		t.Fatalf("lock file content = %q", string(b))
	}
}

func TestVersionRejectsEmptyPath(t *testing.T) {
	if _, err := Version(context.Background(), "   "); err == nil {
		t.Fatal("expected error for empty ffmpeg path")
	}
}
