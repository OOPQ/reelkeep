package source

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListURLManifestAppearsAsListSource(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(cfg, []byte(`[
		{"key":"yt-list","name":"YT List","enabled":true,"capabilities":["scrape"],"provider":"youtube","listUrl":"https://www.youtube.com/playlist?list=x","listLimit":20}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(cfg)
	if err != nil {
		t.Fatal(err)
	}
	infos := r.ListSources()
	if len(infos) != 1 || infos[0].Key != "yt-list" || infos[0].Provider != "youtube" || infos[0].ListURL == "" || infos[0].Origin != "builtin" {
		t.Fatalf("list sources = %+v", infos)
	}
}

func TestDeprecatedSourceNotAutoEnabled(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(cfg, []byte(`[
		{"key":"old","name":"Old","enabled":true,"deprecated":true,"capabilities":["scrape"],"ranks":[{"key":"all","label":"全部"}]},
		{"key":"new","name":"New","enabled":true,"tier":"builtin","capabilities":["scrape"],"ranks":[{"key":"all","label":"全部"}]}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := r.Enabled()
	if len(got) != 1 || got[0].Key != "new" {
		t.Fatalf("enabled = %+v", got)
	}
}
