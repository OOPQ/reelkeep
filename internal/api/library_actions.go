package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func (s *Server) handleFav(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
		On     bool     `json:"on"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	if err := s.st.SetFav(body.Tokens, body.On); err != nil {
		bad(w, err.Error())
		return
	}
	val := "0"
	if body.On {
		val = "1"
	}
	s.eachRow(body.Tokens, func(row *model.Row) { row.Fav = val })
	s.Bump(true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(body.Tokens)})
}

func (s *Server) handleRate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
		Value  int      `json:"value"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	if body.Value < 0 {
		body.Value = 0
	}
	if body.Value > 5 {
		body.Value = 5
	}
	if err := s.st.SetRating(body.Tokens, body.Value); err != nil {
		bad(w, err.Error())
		return
	}
	val := strconv.Itoa(body.Value)
	s.eachRow(body.Tokens, func(row *model.Row) { row.Rating = val })
	s.Bump(true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(body.Tokens)})
}

func (s *Server) handleMark(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
		Status string   `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	switch body.Status {
	case "new", "done", "failed", "recycled", "sent", "ignored":
	default:
		bad(w, "未知状态: "+body.Status)
		return
	}
	if body.Status == "recycled" {
		if err := s.st.Trash(body.Tokens); err != nil {
			bad(w, err.Error())
			return
		}
		now := time.Now().Format("2006-01-02 15:04:05")
		s.eachRow(body.Tokens, func(row *model.Row) {
			if row.Status != "recycled" {
				row.RecycledFrom = row.Status
			}
			row.Status = "recycled"
			row.RecycledAt = now
		})
	} else {
		if err := s.st.SetStatus(body.Tokens, body.Status); err != nil {
			bad(w, err.Error())
			return
		}
		s.eachRow(body.Tokens, func(row *model.Row) { row.Status = body.Status })
	}
	s.Bump(true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(body.Tokens)})
}

func (s *Server) handleWatched(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
		On     bool     `json:"on"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	if err := s.st.SetWatched(body.Tokens, body.On); err != nil {
		bad(w, err.Error())
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	s.eachRow(body.Tokens, func(row *model.Row) {
		if body.On {
			row.LastPlay = now
		} else {
			row.LastPlay = ""
		}
	})
	s.Bump(true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(body.Tokens)})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	s.mu.RLock()
	prev := map[string]string{}
	for _, row := range s.rows {
		prev[row.Token] = row.RecycledFrom
	}
	s.mu.RUnlock()
	if err := s.st.Restore(body.Tokens); err != nil {
		bad(w, err.Error())
		return
	}
	s.eachRow(body.Tokens, func(row *model.Row) {
		st := prev[row.Token]
		if st == "" {
			st = "new"
		}
		row.Status = st
		row.RecycledAt = ""
		row.RecycledFrom = ""
	})
	s.Bump(true)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(body.Tokens)})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	var body struct {
		Tokens    []string `json:"tokens"`
		Purge     bool     `json:"purge"`
		Permanent bool     `json:"permanent"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	if locked := s.protectedTokens(body.Tokens); len(locked) > 0 {
		bad(w, "以下条目在查重保护目录中，已阻止删除："+strings.Join(locked, ", "))
		return
	}
	if !body.Purge && !body.Permanent {
		// 未显式要求彻底删除时，只移入回收站，避免误删文件
		if err := s.st.Trash(body.Tokens); err != nil {
			bad(w, err.Error())
			return
		}
		now := time.Now().Format("2006-01-02 15:04:05")
		s.eachRow(body.Tokens, func(row *model.Row) {
			if row.Status != "recycled" {
				row.RecycledFrom = row.Status
			}
			row.Status = "recycled"
			row.RecycledAt = now
		})
		s.Bump(true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "trashed": len(body.Tokens)})
		return
	}

	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	idx := s.index
	s.mu.RUnlock()

	now := time.Now().Format("2006-01-02 15:04:05")
	var files []string
	var records []model.DeletedToken
	for _, tk := range body.Tokens {
		tk = s.st.ResolveToken(tk)
		row, ok := findRow(rows, tk)
		if !ok {
			continue
		}
		if file, ok := resolveFileIn(rows, idx, s.paths.Content, tk); ok {
			files = append(files, file)
		}
		records = append(records, model.DeletedToken{
			Token: row.Token, Source: row.Source, Title: row.Title, DeletedAt: now,
			UID: model.MediaUID(row.Source, row.SourceID, row.Token),
		})
	}
	if len(records) == 0 {
		bad(w, "台账里没有这些条目")
		return
	}
	// 先删台账再删文件：文件删失败只会留下孤立文件（可再扫盘），
	// 反过来则会出现「文件没了、记录还在」的死条目。
	if err := s.st.RemovePermanently(tokensOf(records), records); err != nil {
		bad(w, err.Error())
		return
	}
	var fileErrs []string
	for _, f := range files {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			fileErrs = append(fileErrs, filepath.Base(f)+": "+err.Error())
		}
	}
	for _, d := range records {
		uid := d.UID
		if uid == "" {
			uid = model.MediaUID(d.Source, "", d.Token)
		}
		s.dropPreview(uid)
	}

	set := map[string]bool{}
	for _, d := range records {
		set[d.Token] = true
	}
	s.mu.Lock()
	kept := make([]model.Row, 0, len(s.rows))
	for _, row := range s.rows {
		if !set[row.Token] {
			kept = append(kept, row)
		}
	}
	s.rows = kept
	for _, d := range records {
		s.deleted[strings.ToLower(d.Token)] = d
		if d.UID != "" {
			s.deleted[strings.ToLower(d.UID)] = d
		}
		s.uids.Delete(d.Token)
	}
	deletedCopy := make(map[string]model.DeletedToken, len(s.deleted))
	for k, v := range s.deleted {
		deletedCopy[k] = v
	}
	s.rev++
	s.rowsRev++
	s.mu.Unlock()

	_ = store.SaveDeletedJSON(s.paths.DataDir, deletedCopy)
	s.logbuf.Add("delete", fmt.Sprintf("彻底删除 %d 条", len(records)))
	s.invalidateStorageOverview()
	resp := map[string]any{"ok": true, "deleted": len(records)}
	if len(fileErrs) > 0 {
		s.logbuf.Add("delete", fmt.Sprintf("文件删除失败 %d 个", len(fileErrs)))
		resp["fileErrors"] = fileErrs
	}
	writeJSON(w, http.StatusOK, resp)
}

func tokensOf(list []model.DeletedToken) []string {
	out := make([]string, 0, len(list))
	for _, d := range list {
		out = append(out, d.Token)
	}
	return out
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	changed, err := s.Scan(true)
	if err != nil {
		bad(w, err.Error())
		return
	}
	s.mu.RLock()
	idx := s.index
	downloaded := 0
	for i := range s.rows {
		if s.rows[i].FileName != "" {
			downloaded++
		}
	}
	total := len(s.rows)
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"files":      len(idx.Files),
		"downloaded": downloaded,
		"missing":    total - downloaded,
		"changed":    changed,
		"partial":    len(idx.Partial),
		"dir":        s.paths.Content,
		"exists":     idx.Exists,
	})
}
func (s *Server) eachRow(tokens []string, fn func(*model.Row)) {
	set := make(map[string]bool, len(tokens))
	for _, t := range tokens {
		set[t] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rows {
		if set[s.rows[i].Token] {
			fn(&s.rows[i])
		}
	}
}

func findRow(rows []model.Row, token string) (model.Row, bool) {
	for i := range rows {
		if rows[i].Token == token {
			return rows[i], true
		}
	}
	lower := strings.ToLower(token)
	for i := range rows {
		if strings.ToLower(rows[i].Token) == lower {
			return rows[i], true
		}
	}
	return model.Row{}, false
}
