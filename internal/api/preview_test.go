package api

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestGeneratePreviewGIF(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("没有 ffmpeg")
	}
	s, st, ts, paths := newAcceptanceServer(t)
	dir := filepath.Join(paths.Content, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(dir, "preview-test.mp4")
	cmd := exec.Command(ff, "-y", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=320x180:rate=24",
		"-t", "2", "-pix_fmt", "yuv420p", video)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make video: %s %v", out, err)
	}
	row := model.Row{
		Token: "preview-test", Status: "done", Source: "local", Title: "Preview",
		FileName: "preview-test.mp4", FilePath: video,
	}
	if err := st.UpsertRows([]model.Row{row}); err != nil {
		t.Fatal(err)
	}
	reloadRows(t, s)
	fi, err := os.Stat(video)
	if err != nil {
		t.Fatal(err)
	}
	uid := s.coverUID(row)
	if err := st.EnsurePreviewAsset(uid, video, fi.Size(), fi.ModTime().Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}
	asset, ok, err := st.PreviewAsset(uid)
	if err != nil || !ok {
		t.Fatalf("asset: %v %v", ok, err)
	}
	s.processPreviewAsset(context.Background(), asset)
	asset, ok, err = st.PreviewAsset(uid)
	if err != nil || !ok || asset.State != "ready" {
		t.Fatalf("preview asset = %+v ok=%v err=%v", asset, ok, err)
	}
	b, err := os.ReadFile(s.previewPath(uid))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 12 || string(b[4:8]) != "ftyp" {
		t.Fatalf("not a mp4: %q", b[:min(12, len(b))])
	}
	state := getJSON(t, ts, "/api/state")
	rows, _ := state["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	rowObj, _ := rows[0].(map[string]any)
	preview, _ := rowObj["preview"].(map[string]any)
	if preview == nil || preview["state"] != "ready" || preview["version"] == "" {
		t.Fatalf("preview ref = %v", rowObj["preview"])
	}
	rowsOut := getJSON(t, ts, "/api/rows?limit=10")
	rows, _ = rowsOut["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("rows endpoint = %v", rowsOut)
	}
	rowObj, _ = rows[0].(map[string]any)
	preview, _ = rowObj["preview"].(map[string]any)
	if preview == nil || preview["state"] != "ready" || preview["version"] == "" {
		t.Fatalf("rows preview ref = %v", rowObj["preview"])
	}
	resp, err := http.Get(ts.URL + "/api/preview?token=preview-test")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("preview response = %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}
