package download

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

func TestStreamReaderReadsGrowingPart(t *testing.T) {
	content := bytes.Repeat([]byte("stream-data-"), 64*1024)
	first := len(content) / 2
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", itoa(len(content)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(content[:first])
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-release
		_, _ = w.Write(content[first:])
	}))
	defer srv.Close()

	row := model.Row{Token: "stream1", Status: "new", Source: "demo", URL: srv.URL + "/a.mp4"}
	m, _, _ := newTestManager(t, source.EmptyRegistry(), row)
	if _, err := m.Enqueue(model.DownloadTask{
		Token: "stream1", Source: "demo", URL: row.URL, Mode: "http", State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "stream1", "downloading", 10*time.Second)
	reader, total, known, err := m.OpenStream(context.Background(), "stream1")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if !known || total != int64(len(content)) {
		t.Fatalf("total=%d known=%v, want %d", total, known, len(content))
	}
	buf := make([]byte, 16)
	if _, err := io.ReadFull(reader, buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf, content[:16]) {
		t.Fatalf("prefix = %q", buf)
	}
	close(release)
	waitState(t, m, "stream1", "done", 10*time.Second)
}

func TestStreamReaderParallelPart(t *testing.T) {
	content := bytes.Repeat([]byte("parallel-stream-"), 256*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "p.mp4", time.Now(), bytes.NewReader(content))
	}))
	defer srv.Close()

	row := model.Row{Token: "stream2", Status: "new", Source: "demo", URL: srv.URL + "/p.mp4"}
	m, _, _ := newTestManager(t, source.EmptyRegistry(), row)
	m.SetSettings(Settings{Concurrent: 1, HTTPConnections: 4})
	if _, err := m.Enqueue(model.DownloadTask{
		Token: "stream2", Source: "demo", URL: row.URL, Mode: "http", State: "queued",
	}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		for _, item := range m.Info().Items {
			if item.Token == "stream2" && (item.State == "downloading" || item.State == "done") {
				ready = true
			}
		}
		if ready {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		t.Fatal("stream2 did not start")
	}
	reader, _, known, err := m.OpenStream(context.Background(), "stream2")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if !known {
		t.Fatal("parallel total should be known")
	}
	buf := make([]byte, 24)
	if _, err := io.ReadFull(reader, buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf, content[:24]) {
		t.Fatalf("prefix = %q", buf)
	}
}

func itoa(n int) string {
	// Small local helper to avoid pulling strconv into the test's imports.
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
