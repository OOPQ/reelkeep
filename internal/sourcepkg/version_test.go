package sourcepkg

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractBundleRejectsTraversalAndListsVersions(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("source.json")
	_, _ = f.Write([]byte(`{"id":"demo"}`))
	f, _ = zw.Create("extractor/demo.exe")
	_, _ = f.Write([]byte("bin"))
	f, _ = zw.Create("../escape.txt")
	_, _ = f.Write([]byte("bad"))
	_ = zw.Close()

	root := t.TempDir()
	dest := filepath.Join(root, ".native", "demo", "v1")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractBundle(buf.Bytes(), dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "escape.txt")); err == nil {
		t.Fatal("zip traversal escaped destination")
	}
	store := VersionStore{SourcesDir: root}
	if err := os.WriteFile(filepath.Join(dest, "source.json"), []byte(`{"id":"demo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	versions := store.ListVersions("demo")
	if len(versions) != 1 || versions[0] != "v1" {
		t.Fatalf("versions = %v", versions)
	}
}
