package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestMediaStreamServesFinalFileRange(t *testing.T) {
	s, st, _, paths := newAcceptanceServer(t)
	dir := filepath.Join(paths.Content, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "stream-test.mp4")
	if err := os.WriteFile(file, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertRows([]model.Row{{
		Token: "stream-test", Source: "demo", Status: "done", Title: "Stream",
		FileName: "stream-test.mp4", FilePath: file,
	}}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	s.mu.Lock()
	s.mediaKey = "test-key"
	s.mu.Unlock()

	req := httptest.NewRequest(http.MethodGet, "/media/stream/stream-test.mp4?k=test-key", nil)
	req.Header.Set("Range", "bytes=2-5")
	rec := httptest.NewRecorder()
	s.MediaHandler().ServeHTTP(rec, req)
	if !streamPlayEnabled {
		if rec.Code != http.StatusNotFound {
			t.Fatalf("disabled stream status = %d", rec.Code)
		}
		return
	}
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "2345" {
		t.Fatalf("body = %q", got)
	}
}
