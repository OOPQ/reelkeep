package api

import (
	"testing"

	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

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
