package extractor

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestHelperProcess 被子进程复用：go test -test.run=TestHelperProcess。
func TestHelperProcess(t *testing.T) {
	if os.Getenv("REELKEEP_TEST_EXTRACTOR") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		var req Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			os.Exit(1)
		}
		switch req.Method {
		case "handshake":
			_ = enc.Encode(Response{ID: req.ID, Result: json.RawMessage(`{"protocol":1,"id":"helper","version":"1.0.0","capabilities":["scrape","detail","download"]}`)})
		case "list":
			_ = enc.Encode(Response{ID: req.ID, Result: json.RawMessage(`{"rows":[{"id":"a","title":"A","pageUrl":"https://example.com/a","playable":"https://cdn/a.mp4","downloadMode":"http"}]}`)})
		case "detail":
			_ = enc.Encode(Response{ID: req.ID, Result: json.RawMessage(`{"row":{"id":"a","title":"A detail","pageUrl":"https://example.com/a","playable":"https://cdn/a.mp4"}}`)})
		case "resolve":
			_ = enc.Encode(Response{ID: req.ID, Result: json.RawMessage(`{"url":"https://cdn/a.mp4","mode":"http"}`)})
		case "health":
			_ = enc.Encode(Response{ID: req.ID, Result: json.RawMessage(`{"ok":true}`)})
		default:
			_ = enc.Encode(Response{ID: req.ID, Error: &Error{Code: "unknown", Message: req.Method}})
		}
	}
}

func TestHostCall(t *testing.T) {
	h := NewHost(os.Args[0], []string{"-test.run=TestHelperProcess"}, "")
	h.Env = []string{"REELKEEP_TEST_EXTRACTOR=1"}
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hs, err := h.Handshake(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if hs.ID != "helper" || hs.Protocol != 1 {
		t.Fatalf("handshake = %+v", hs)
	}
	var out ListResult
	if err := h.Call(ctx, "list", ListParams{Rank: "latest", Page: 1, Limit: 1}, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 1 || out.Rows[0].ID != "a" {
		t.Fatalf("list = %+v", out)
	}
}

func TestHostTimeoutKillsProcess(t *testing.T) {
	h := NewHost(os.Args[0], []string{"-test.run=TestHelperProcess"}, "")
	h.Env = []string{"REELKEEP_TEST_EXTRACTOR=1"}
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	err := h.Call(ctx, "list", ListParams{}, &ListResult{})
	if err == nil {
		t.Fatal("expected timeout")
	}
}
