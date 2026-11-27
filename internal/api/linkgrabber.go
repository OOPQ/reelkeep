package api

import (
	"net/http"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

func (s *Server) handleLinkCandidates(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListLinkCandidates()
	if err != nil {
		bad(w, err.Error())
		return
	}
	if items == nil {
		items = []model.LinkCandidate{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleLinkCandidateStatus(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int64 `json:"ids"`
		Status string  `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	switch body.Status {
	case "pending", "queued", "added", "ignored", "failed":
	default:
		bad(w, "候选状态不合法")
		return
	}
	if len(body.IDs) == 0 {
		bad(w, "ids 为空")
		return
	}
	if err := s.st.SetLinkCandidateStatus(body.IDs, body.Status); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLinkCandidateDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	if len(body.IDs) == 0 {
		bad(w, "ids 为空")
		return
	}
	if err := s.st.DeleteLinkCandidates(body.IDs); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// linkCandidateURLs 给后续提交复用：只取仍可提交的 URL。
func (s *Server) linkCandidateURLs(ids []int64) ([]string, error) {
	items, err := s.st.ListLinkCandidates()
	if err != nil {
		return nil, err
	}
	want := make(map[int64]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	var out []string
	for _, it := range items {
		if want[it.ID] && strings.TrimSpace(it.URL) != "" {
			out = append(out, it.URL)
		}
	}
	return out, nil
}
