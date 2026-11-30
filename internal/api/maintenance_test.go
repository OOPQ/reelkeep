package api

import "testing"

func TestMaintenanceAuditEndpoint(t *testing.T) {
	_, _, ts, _ := newAcceptanceServer(t)
	out := getJSON(t, ts, "/api/maintenance/audit")
	if out["ok"] != true {
		t.Fatalf("audit response = %v", out)
	}
	report, _ := out["report"].(map[string]any)
	if report == nil {
		t.Fatalf("missing report: %v", out)
	}
	if _, ok := report["issues"].([]any); !ok {
		t.Fatalf("missing issues: %v", report)
	}
}
