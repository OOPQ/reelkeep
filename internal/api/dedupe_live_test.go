package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestDedupeScanEndToEnd(t *testing.T) {
	cli := os.Getenv("CZKAWKA_CLI_PATH")
	if cli == "" {
		t.Skip("设置 CZKAWKA_CLI_PATH 后运行")
	}
	fs := &fakeURLSource{token: "fake@1", newURL: "https://cdn.example.com/v.mp4"}
	s, _, ts := newP2Server(t, fs, nil)

	media := func(name string) string {
		p := filepath.Join(s.paths.Content, "pektino", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	data := bytes.Repeat([]byte("video-data-"), 4096)
	a, b := media("a.mp4"), media("b.mp4")
	if err := os.WriteFile(a, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, data, 0o644); err != nil {
		t.Fatal(err)
	}
	rows := []model.Row{
		{Token: "a", Source: "pektino", SourceID: "a", Title: "A", Status: "done", FileName: "a.mp4", FilePath: a, FileSize: "45056"},
		{Token: "b", Source: "pektino", SourceID: "b", Title: "B", Status: "done", FileName: "b.mp4", FilePath: b, FileSize: "45056"},
	}
	if err := s.st.UpsertRows(rows); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.rows = append(s.rows, rows...)
	s.mu.Unlock()

	// 两张相同封面，验证 image 组也能映射回台账。
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	rnd := rand.New(rand.NewSource(1))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			img.Set(x, y, color.RGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), 255})
		}
	}
	var cover bytes.Buffer
	if err := png.Encode(&cover, img); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"a", "b"} {
		if err := os.WriteFile(s.coverPath(token), cover.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s.cfgMu.Lock()
	s.settings.CzkawkaPath = cli
	s.cfgMu.Unlock()

	body, _ := json.Marshal(map[string]any{})
	resp, err := http.Post(ts.URL+"/api/dedupe/scan", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		t.Fatalf("启动查重失败: %v", out)
	}
	_ = resp.Body.Close()

	var last map[string]any
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Get(ts.URL + "/api/dedupe")
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(res.Body).Decode(&last)
		_ = res.Body.Close()
		job, _ := last["job"].(map[string]any)
		if job == nil || job["running"] != true {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	job, _ := last["job"].(map[string]any)
	if job != nil && job["error"] != "" && job["error"] != nil {
		t.Fatalf("查重失败: %v", job)
	}
	groups, _ := last["groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("期望 1 组，实际 %d: %v", len(groups), last)
	}
	group := groups[0].(map[string]any)
	items := group["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("期望 2 项，实际 %v", items)
	}
	kinds, _ := group["kinds"].([]any)
	if len(kinds) < 2 {
		t.Fatalf("应同时命中 exact 与 image: %v", group)
	}

	ignoreBody, _ := json.Marshal(map[string]any{"tokens": []string{"a", "b"}})
	resp, err = http.Post(ts.URL+"/api/dedupe/ignore", "application/json", bytes.NewReader(ignoreBody))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	res, err := http.Get(ts.URL + "/api/dedupe")
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(res.Body).Decode(&last)
	_ = res.Body.Close()
	groups, _ = last["groups"].([]any)
	if len(groups) != 0 {
		t.Fatalf("忽略后不应再出现该组: %v", groups)
	}
}
