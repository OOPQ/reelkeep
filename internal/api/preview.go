package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func (s *Server) previewRef(row model.Row, asset store.PreviewAsset, ok bool) *model.PreviewRef {
	uid := s.coverUID(row)
	ref := model.PreviewRef{UID: uid, State: "idle"}
	if strings.TrimSpace(row.FilePath) == "" {
		ref.State = "unavailable"
		return &ref
	}
	if ok {
		ref.State = asset.State
		ref.Format = asset.Format
		ref.Version = asset.Version
		ref.Error = asset.LastError
	}
	if ref.State == "ready" {
		path := s.previewPath(uid)
		if ref.Format == "gif" {
			path = s.previewGifPath(uid)
		}
		if st, err := os.Stat(path); err != nil || st.Size() <= 1024 {
			ref.State = "retry"
			ref.Error = "预览文件不存在"
		}
	}
	return &ref
}

func (s *Server) populateRowPreviews(rows []model.Row) {
	if len(rows) == 0 {
		return
	}
	uids := make([]string, 0, len(rows))
	for i := range rows {
		uids = append(uids, s.coverUID(rows[i]))
	}
	assets, err := s.st.PreviewAssets(uids)
	if err != nil {
		return
	}
	for i := range rows {
		a, ok := assets[s.coverUID(rows[i])]
		rows[i].Preview = s.previewRef(rows[i], a, ok)
	}
}

func (s *Server) dropPreview(uid string) {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return
	}
	_ = os.Remove(s.previewPath(uid))
	_ = os.Remove(s.previewGifPath(uid))
	if s.st != nil {
		_ = s.st.DeletePreviewAsset(uid)
	}
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if !validToken(token) {
		http.NotFound(w, r)
		return
	}
	row, ok := s.rowByToken(token)
	if !ok {
		row, ok = s.rowByUID(token)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	uid := s.coverUID(row)
	a, ok, _ := s.st.PreviewAsset(uid)
	if !ok || a.State != "ready" {
		http.NotFound(w, r)
		return
	}
	path := s.previewPath(uid)
	if a.Format == "gif" {
		path = s.previewGifPath(uid)
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	s.st.TouchPreviewAsset(uid)
	contentType := a.MIME
	if contentType == "" {
		contentType = "video/mp4"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	mod := time.Now()
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", a.UpdatedAt, time.Local); err == nil {
		mod = t
	}
	http.ServeContent(w, r, uid+filepath.Ext(path), mod, f)
}

func (s *Server) handlePreviewEnsure(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Token) == "" {
		bad(w, "token 为空")
		return
	}
	row, ok := s.rowByToken(body.Token)
	if !ok {
		row, ok = s.rowByUID(body.Token)
	}
	if !ok {
		bad(w, "条目不存在")
		return
	}
	if strings.TrimSpace(row.FilePath) == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": "unavailable"})
		return
	}
	uid := s.coverUID(row)
	_ = s.st.PrioritizePreviewAsset(uid)
	if a, ok, _ := s.st.PreviewAsset(uid); ok {
		if a.State == "ready" {
			if fi, err := os.Stat(row.FilePath); err == nil &&
				a.SourceSize == fi.Size() &&
				a.SourceMtime == fi.ModTime().Format("2006-01-02 15:04:05") {
				writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": a.State, "version": a.Version, "format": a.Format})
				return
			}
			s.EnqueuePreview(uid)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": "queued"})
			return
		}
		s.EnqueuePreview(uid)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": a.State, "error": a.LastError})
		return
	}
	s.EnqueuePreview(uid)
	_ = s.st.PrioritizePreviewAsset(uid)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": "queued"})
}

func (s *Server) handlePreviewStatus(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		bad(w, "token 为空")
		return
	}
	row, ok := s.rowByToken(token)
	if !ok {
		row, ok = s.rowByUID(token)
	}
	if !ok {
		bad(w, "条目不存在")
		return
	}
	uid := s.coverUID(row)
	a, ok, _ := s.st.PreviewAsset(uid)
	ref := s.previewRef(row, a, ok)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "preview": ref})
}
