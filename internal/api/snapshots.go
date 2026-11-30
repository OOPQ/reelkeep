package api

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Snapshot 是时间轴快照。
type Snapshot struct {
	Name      string  `json:"name"`
	Time      float64 `json:"time"`
	CreatedAt string  `json:"createdAt"`
	URL       string  `json:"url"`
	IsCover   bool    `json:"isCover,omitempty"`
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	tk := r.URL.Query().Get("token")
	cm := s.readCoverMap()
	entries, err := os.ReadDir(s.paths.Snapshots)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []Snapshot{}})
		return
	}
	items := make([]Snapshot, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".jpg") {
			continue
		}
		name := e.Name()
		base := strings.TrimSuffix(name, filepath.Ext(name))
		i := strings.LastIndex(base, "_")
		if i <= 0 {
			continue
		}
		rest := base[:i]
		j := strings.LastIndex(rest, "_")
		if j <= 0 {
			continue
		}
		rowToken, timeStr := rest[:j], rest[j+1:]
		if tk != "" && rowToken != tk {
			continue
		}
		t, err := strconv.ParseFloat(timeStr, 64)
		if err != nil {
			continue
		}
		created := ""
		if info, err := e.Info(); err == nil {
			created = info.ModTime().Format("2006-01-02 15:04:05")
		}
		items = append(items, Snapshot{
			Name:      name,
			Time:      t,
			CreatedAt: created,
			IsCover:   cm[rowToken] == name,
			URL: "/api/snapshot/image?token=" + url.QueryEscape(rowToken) +
				"&name=" + url.QueryEscape(name),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Time != items[j].Time {
			return items[i].Time < items[j].Time
		}
		return items[i].Name < items[j].Name
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleSnapshotJobs(w http.ResponseWriter, r *http.Request) {
	items := s.snapshotJobs(r.URL.Query().Get("token"))
	if items == nil {
		items = []*snapshotJob{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleSnapshotImage(w http.ResponseWriter, r *http.Request) {
	tk := r.URL.Query().Get("token")
	name := r.URL.Query().Get("name")
	if !validToken(tk) || name == "" || !strings.HasPrefix(name, tk+"_") || !validSnapshotName(name) {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	p := filepath.Join(s.paths.Snapshots, name)
	if !inside(s.paths.Snapshots, p) {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}
