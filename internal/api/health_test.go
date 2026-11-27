package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestBackupRestorePrepareAndCancel(t *testing.T) {
	fs := &fakeURLSource{token: "fake@1", newURL: ""}
	_, _, ts := newP2Server(t, fs, nil)
	resp, err := http.Post(ts.URL+"/api/backup", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		Item struct {
			Name string `json:"name"`
		} `json:"item"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&created)
	_ = resp.Body.Close()
	name := created.Item.Name
	body, _ := json.Marshal(map[string]any{"name": name})
	resp, err = http.Post(ts.URL+"/api/backup/restore", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var prepared struct {
		OK bool `json:"ok"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&prepared)
	_ = resp.Body.Close()
	if !prepared.OK {
		t.Fatalf("准备恢复失败: %+v", prepared)
	}
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/backup/restore", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("取消恢复失败: %d", resp.StatusCode)
	}
}

func TestBackupEndpoints(t *testing.T) {
	fs := &fakeURLSource{token: "fake@1", newURL: ""}
	_, _, ts := newP2Server(t, fs, nil)
	resp, err := http.Post(ts.URL+"/api/backup", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		OK   bool `json:"ok"`
		Item struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		} `json:"item"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if !out.OK || out.Item.Name == "" || out.Item.Size == 0 {
		t.Fatalf("手动备份失败: %+v", out)
	}
	resp, err = http.Get(ts.URL + "/api/backups")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		OK    bool `json:"ok"`
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&list)
	_ = resp.Body.Close()
	if !list.OK || len(list.Items) == 0 {
		t.Fatalf("备份列表为空: %+v", list)
	}
}

func TestHealthScanAndRefresh(t *testing.T) {
	fs := &fakeURLSource{token: "fake@1", newURL: "https://cdn.example.com/v.mp4"}
	s, st, ts := newP2Server(t, fs, nil)
	content := s.paths.Content
	if err := os.MkdirAll(content, 0o755); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(content, "good.mp4")
	if err := os.WriteFile(good, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	zero := filepath.Join(content, "zero.mp4")
	if err := os.WriteFile(zero, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	badExt := filepath.Join(content, "bad.txt")
	if err := os.WriteFile(badExt, []byte("not a video"), 0o644); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(content, "orphan.mp4")
	if err := os.WriteFile(orphan, []byte("orphan"), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := []model.Row{
		{Token: "good", Status: "done", FilePath: good, FileName: "good.mp4", FileSize: "10"},
		{Token: "missing", Status: "done", FilePath: filepath.Join(content, "gone.mp4"), FileName: "gone.mp4"},
		{Token: "zero", Status: "done", FilePath: zero, FileName: "zero.mp4"},
		{Token: "ext", Status: "done", FilePath: badExt, FileName: "bad.txt"},
		{Token: "stale", Status: "done", FilePath: good, FileName: "good.mp4", FileSize: "1"},
	}
	if err := st.UpsertRows(rows); err != nil {
		t.Fatal(err)
	}
	// 让 server 的内存行与库一致。
	reloadRows(t, s)

	resp, err := http.Post(ts.URL+"/api/health/scan", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		OK     bool         `json:"ok"`
		Report healthReport `json:"report"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if !out.OK {
		t.Fatalf("体检失败: %+v", out)
	}
	got := map[string]bool{}
	for _, issue := range out.Report.Issues {
		got[issue.Issue] = true
	}
	for _, kind := range []string{"missing", "zero", "extension", "size_mismatch"} {
		if !got[kind] {
			t.Fatalf("缺少 %s 问题: %+v", kind, out.Report.Issues)
		}
	}
	if len(out.Report.Orphans) != 1 || out.Report.Orphans[0].Path != orphan {
		t.Fatalf("应识别孤立文件: %+v", out.Report.Orphans)
	}

	body, _ := json.Marshal(map[string]any{"tokens": []string{"stale"}})
	resp, err = http.Post(ts.URL+"/api/health/refresh", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var refreshed struct {
		OK        bool     `json:"ok"`
		Refreshed int      `json:"refreshed"`
		Errors    []string `json:"errors"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&refreshed)
	_ = resp.Body.Close()
	if !refreshed.OK || refreshed.Refreshed != 1 {
		t.Fatalf("刷新文件信息失败: %+v", refreshed)
	}
	row, ok, err := st.GetRow("stale")
	if err != nil || !ok || row.FileSize != "10" {
		t.Fatalf("文件大小未刷新: %+v %v", row, err)
	}
}
