package api

import "testing"

func TestToolChannel(t *testing.T) {
	cases := map[string]string{
		"2026.11.23":        "stable",
		"v2026.11.23":       "stable",
		"2026.11.24.232653": "nightly",
		"":                  "stable",
	}
	for version, want := range cases {
		if got := toolChannel(version); got != want {
			t.Fatalf("toolChannel(%q)=%q，期望 %q", version, got, want)
		}
	}
}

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
