package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/source"
)

func TestListSourceDownloadScanPipeline(t *testing.T) {
	body := []byte("fake mp4 bytes")
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write(body)
	}))
	defer media.Close()

	s, st, ts, paths := newAcceptanceServer(t)
	s.reg.RegisterList("fake-list", func() source.ListSource { return fakeList{} })
	s.reg.Register("ytdlp", func() source.Source { return fakeDetail{mediaBase: media.URL} })

	status, out := postJSONAccept(t, ts, "/api/scrape", map[string]any{
		"listSource": "fake-list", "rank": "weekly", "limit": 1,
	})
	if status != 200 || out["ok"] != true {
		t.Fatalf("scrape status=%d body=%v", status, out)
	}
	waitJob(t, s)
	applyAllInbox(t, st, ts)

	status, out = postJSONAccept(t, ts, "/api/download", map[string]any{
		"tokens": []string{"youtube@a"},
	})
	if status != 200 || out["ok"] != true {
		t.Fatalf("download status=%d body=%v", status, out)
	}

	deadline := time.Now().Add(15 * time.Second)
	var rowFile string
	for time.Now().Before(deadline) {
		row, ok, err := st.GetRow("youtube@a")
		if err != nil {
			t.Fatal(err)
		}
		if ok && row.FileName != "" {
			rowFile = row.FilePath
			if rowFile == "" {
				rowFile = filepath.Join(paths.Content, row.FileName)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if rowFile == "" {
		tasks, _ := st.LoadTasks()
		t.Fatalf("download did not finish: %+v", tasks)
	}
	if _, err := os.Stat(rowFile); err != nil {
		tasks, _ := st.LoadTasks()
		t.Fatalf("downloaded file missing: %s (%v) tasks=%+v", rowFile, err, tasks)
	}

	status, out = postJSONAccept(t, ts, "/api/scan", nil)
	if status != 200 || out["ok"] != true {
		t.Fatalf("scan status=%d body=%v", status, out)
	}
	if n, _ := out["downloaded"].(float64); n < 1 {
		t.Fatalf("scan downloaded=%v body=%v", out["downloaded"], out)
	}
}
