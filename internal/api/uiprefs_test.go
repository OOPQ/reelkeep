package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestUIPrefsRoundTrip(t *testing.T) {
	fs := &fakeURLSource{token: "fake@1", newURL: ""}
	_, _, ts := newP2Server(t, fs, nil)
	body, _ := json.Marshal(map[string]any{"prefs": map[string]string{
		"pektino.theme": "light",
		"pektino.ui":    `{"state":{"theme":"light"}}`,
	}})
	resp, err := http.Post(ts.URL+"/api/ui-prefs", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if out["ok"] != true {
		t.Fatalf("保存界面偏好失败: %+v", out)
	}
	resp, err = http.Get(ts.URL + "/api/ui-prefs")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Prefs map[string]string `json:"prefs"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&got)
	_ = resp.Body.Close()
	if got.Prefs["pektino.theme"] != "light" {
		t.Fatalf("界面偏好未回读: %+v", got.Prefs)
	}
}
