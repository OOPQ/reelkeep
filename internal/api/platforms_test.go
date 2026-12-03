package api

import (
	"net/http"
	"testing"

	platformpkg "github.com/OOPQ/reelkeep/internal/platform"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

func TestDedupePlatforms(t *testing.T) {
	got := dedupePlatforms([]platformpkg.Platform{
		{ID: "youtube", Name: "YouTube"},
		{ID: "youtube", Name: "YouTube"},
		{ID: "youtube-alt", Name: "YouTube"},
		{ID: "vimeo", Name: "Vimeo"},
	})
	if len(got) != 2 || got[0].ID != "youtube" || got[1].ID != "vimeo" {
		t.Fatalf("dedupe = %+v", got)
	}
}

func TestPlatformsInstallTikTok(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	s.SetRank(rankpkg.New(st))

	list := getJSON(t, ts, "/api/platforms?q=tiktok")
	items, _ := list["platforms"].([]any)
	if len(items) != 1 {
		t.Fatalf("platforms = %v", list)
	}
	item, _ := items[0].(map[string]any)
	if item["configured"] != false || item["installed"] != false {
		t.Fatalf("initial platform = %v", item)
	}

	status, installed := postJSONAccept(t, ts, "/api/platforms/tiktok/install", nil)
	if status != 200 || installed["ok"] != true {
		t.Fatalf("install status=%d body=%v", status, installed)
	}
	charts, _ := installed["charts"].([]any)
	if len(charts) != 1 {
		t.Fatalf("charts = %v", installed)
	}
	chart, _ := charts[0].(map[string]any)
	inner, _ := chart["chart"].(map[string]any)
	if inner["id"] != "platform-tiktok-official" {
		t.Fatalf("chart = %v", chart)
	}

	list = getJSON(t, ts, "/api/platforms?q=tiktok")
	item, _ = list["platforms"].([]any)[0].(map[string]any)
	if item["configured"] != true || item["installed"] != true {
		t.Fatalf("installed platform = %v", item)
	}
}

func TestPlatformLinkOnlyInstall(t *testing.T) {
	s, st, ts, _ := newAcceptanceServer(t)
	s.SetRank(rankpkg.New(st))

	status, installed := postJSONAccept(t, ts, "/api/platforms/x/install", nil)
	if status != 200 || installed["ok"] != true {
		t.Fatalf("install status=%d body=%v", status, installed)
	}
	platform, _ := installed["platform"].(map[string]any)
	if platform["mode"] != "link" {
		t.Fatalf("mode = %v", platform)
	}
	charts, _ := installed["charts"].([]any)
	if len(charts) != 0 {
		t.Fatalf("link-only platform should not create charts: %v", charts)
	}
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/platforms/x", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("uninstall status=%d", resp.StatusCode)
	}
}
