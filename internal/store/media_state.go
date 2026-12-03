package store

import (
	"strings"
)

// MediaState 是榜单/采集箱用来判断数据链路阶段的最小状态。
type MediaState struct {
	HasFile       bool   `json:"hasFile"`
	InLibrary     bool   `json:"inLibrary"`
	DownloadState string `json:"downloadState"` // none | queued | downloading | done | failed
}

const tokenQueryChunk = 400

// TokenMediaStates 批量查询 token 是否已有文件、最近下载任务状态。
// 只读；不修改台账或任务，避免诊断/列表查询产生副作用。
func (s *Store) TokenMediaStates(tokens []string) (map[string]MediaState, error) {
	out := map[string]MediaState{}
	uniq := make([]string, 0, len(tokens))
	seen := map[string]bool{}
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" || seen[token] {
			continue
		}
		seen[token] = true
		uniq = append(uniq, token)
	}
	for start := 0; start < len(uniq); start += tokenQueryChunk {
		end := start + tokenQueryChunk
		if end > len(uniq) {
			end = len(uniq)
		}
		chunk := uniq[start:end]
		ph := placeholders(len(chunk))
		args := make([]any, len(chunk))
		for i, token := range chunk {
			args[i] = token
		}
		rows, err := s.db.Query(`SELECT token, COALESCE(file_path,'') FROM items WHERE token IN (`+ph+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var token, filePath string
			if err := rows.Scan(&token, &filePath); err != nil {
				rows.Close()
				return nil, err
			}
			st := out[token]
			st.InLibrary = true
			st.HasFile = strings.TrimSpace(filePath) != ""
			out[token] = st
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()

		rows, err = s.db.Query(`SELECT token, COALESCE(state,'') FROM download_tasks
			WHERE token IN (`+ph+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var token, state string
			if err := rows.Scan(&token, &state); err != nil {
				rows.Close()
				return nil, err
			}
			st := out[token]
			st.DownloadState = normalizeDownloadState(state)
			out[token] = st
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	for token, st := range out {
		if st.DownloadState == "" {
			st.DownloadState = "none"
			out[token] = st
		}
	}
	for _, token := range uniq {
		if _, ok := out[token]; !ok {
			out[token] = MediaState{DownloadState: "none"}
		}
	}
	return out, nil
}

func normalizeDownloadState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "queued":
		return "queued"
	case "downloading", "paused":
		return "downloading"
	case "done":
		return "done"
	case "failed", "cancelled":
		return "failed"
	default:
		return "none"
	}
}
