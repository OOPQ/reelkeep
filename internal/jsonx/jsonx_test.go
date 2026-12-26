package jsonx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanAndUnmarshalBOM(t *testing.T) {
	bomJSON := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"name":"旧数据"}`)...)
	var got struct {
		Name string `json:"name"`
	}
	if err := Unmarshal(bomJSON, &got); err != nil {
		t.Fatalf("Unmarshal with BOM: %v", err)
	}
	if got.Name != "旧数据" {
		t.Fatalf("got %q", got.Name)
	}
	if string(Clean([]byte("abc"))) != "abc" {
		t.Fatal("Clean should leave non-BOM content intact")
	}
}

func TestReadFileStripsBOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"ok":true}`)...)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"ok":true}` {
		t.Fatalf("got %q", string(b))
	}
	if _, err := ReadFile(filepath.Join(t.TempDir(), "missing.json")); !os.IsNotExist(err) {
		t.Fatalf("expected os.IsNotExist, got %v", err)
	}
}
