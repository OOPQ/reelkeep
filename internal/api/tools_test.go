package api

import "testing"

func TestToolsStatusEndpoint(t *testing.T) {
	_, _, ts, _ := newAcceptanceServer(t)
	out := getJSON(t, ts, "/api/tools/status")
	if out["ok"] != true {
		t.Fatalf("tools status = %v", out)
	}
	tools, _ := out["tools"].(map[string]any)
	if tools == nil {
		t.Fatalf("missing tools map: %v", out)
	}
	for _, id := range []string{"yt-dlp", "ffmpeg", "ffprobe"} {
		if _, ok := tools[id].(map[string]any); !ok {
			t.Fatalf("missing %s: %v", id, tools)
		}
	}
}
