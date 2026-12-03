package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLooksNonMedia(t *testing.T) {
	cases := []struct {
		ct   string
		head string
		want bool
	}{
		{"text/html; charset=utf-8", "<!doctype html>", true},
		{"application/octet-stream", "<html><body>x</body></html>", true},
		{"image/jpeg", "", true},
		{"application/octet-stream", "\x89PNG\r\n", true},
		{"video/mp4", "", false},
		{"text/plain", "#EXTM3U", false},
		{"", "", false},
	}
	for _, c := range cases {
		if got := LooksNonMedia(c.ct, []byte(c.head)); got != c.want {
			t.Fatalf("LooksNonMedia(%q, %q)=%v want %v", c.ct, c.head, got, c.want)
		}
	}
}

func TestProbeMedia(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/page" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><html></html>"))
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("\x00\x00\x00\x18ftypmp42"))
	}))
	defer srv.Close()

	httpClient := srv.Client()
	ok, err := ProbeMedia(context.Background(), httpClient, srv.URL+"/page", nil)
	if err != nil || ok.Media {
		t.Fatalf("page probe=%+v err=%v", ok, err)
	}
	media, err := ProbeMedia(context.Background(), httpClient, srv.URL+"/video.mp4", nil)
	if err != nil || !media.Media || media.Mode != ModeHTTP {
		t.Fatalf("media probe=%+v err=%v", media, err)
	}
}
