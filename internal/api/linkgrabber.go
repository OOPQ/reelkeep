package api

import "strings"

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
