package rule

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/source"
)

func TestImportBundleNative(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(filepath.Join(dir, "sources"), source.EmptyRegistry())
	manifest := `{
	  "schema": 2, "id": "mysite", "name": "My Site", "version": "1.0.0",
	  "baseUrl": "https://example.com", "capabilities": ["scrape", "detail", "download"],
	  "list": {"ranks": [{"key": "latest", "label": "最新"}]},
	  "extractor": {"runtime": "native", "protocol": 1, "command": "extractor/fake.exe"}
	}`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("source.json")
	_, _ = f.Write([]byte(manifest))
	f, _ = zw.Create("extractor/fake.exe")
	_, _ = f.Write([]byte("fake"))
	_ = zw.Close()
	p, err := m.ImportBundle(buf.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "mysite" || p.Extractor == nil {
		t.Fatalf("package = %+v", p)
	}
	if _, err := os.Stat(filepath.Join(dir, "sources", ".native", "mysite", "1.0.0", "extractor", "fake.exe")); err != nil {
		t.Fatalf("binary not extracted: %v", err)
	}
	if _, ok := m.reg.GetList("mysite"); !ok {
		t.Fatal("native source not registered as list source")
	}
}
