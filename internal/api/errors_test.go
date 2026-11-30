package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIErrorEnvelopeHasCodeAndRequestID(t *testing.T) {
	_, ts := newP3Server(t)

	resp, err := http.Post(ts.URL+"/api/fav", "application/json", strings.NewReader("{"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != false {
		t.Fatalf("ok = %v", body["ok"])
	}
	if body["code"] != errInvalidJSON {
		t.Fatalf("code = %v, want %s", body["code"], errInvalidJSON)
	}
	if body["error"] != "invalid json" || body["message"] != "invalid json" {
		t.Fatalf("error/message = %v/%v", body["error"], body["message"])
	}
	requestID := resp.Header.Get("X-Request-Id")
	if requestID == "" {
		t.Fatal("缺少 X-Request-Id")
	}
	if body["requestId"] != requestID {
		t.Fatalf("requestId = %v, header = %s", body["requestId"], requestID)
	}
}

func TestAPIErrorHelpers(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Header().Set("X-Request-Id", "req-1")
	conflict(rec, errTaskRunning, "busy")
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != errTaskRunning || body["retryable"] != true || body["requestId"] != "req-1" {
		t.Fatalf("unexpected body: %#v", body)
	}
}

func TestRequestIDOnSuccess(t *testing.T) {
	_, ts := newP3Server(t)
	resp, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("X-Request-Id"); got == "" {
		t.Fatal("成功响应也应带 X-Request-Id")
	}
}
