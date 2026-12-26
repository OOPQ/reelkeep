package api

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/download"
	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/scan"
)

const streamPlayEnabled = false

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	// Edge playback is temporarily disabled while buffering/seek behavior is
	// being reworked. Keep the endpoint dormant so the feature can be turned
	// back on without reintroducing the old UI.
	if !streamPlayEnabled {
		http.NotFound(w, r)
		return
	}
	s.mu.RLock()
	key := s.mediaKey
	s.mu.RUnlock()
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("k")), []byte(key)) != 1 {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/media/stream/")
	name = strings.TrimSuffix(name, ".mp4")
	token := name
	if !validToken(token) {
		http.NotFound(w, r)
		return
	}
	if s.st != nil {
		token = s.st.ResolveToken(token)
	}

	// Completed files keep using the normal media path.
	s.mu.RLock()
	file, ok := resolveFileIn(s.rows, s.index, s.paths.Content, token)
	s.mu.RUnlock()
	if ok {
		s.serveMediaFile(w, r, file)
		return
	}
	if s.dl == nil {
		http.NotFound(w, r)
		return
	}
	src, err := s.dl.StreamSource(token)
	if err != nil {
		if errors.Is(err, download.ErrStreamNoTask) {
			http.Error(w, "下载任务尚未开始", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if !src.Streamable {
		http.Error(w, "该视频需要下载完成后播放", http.StatusConflict)
		return
	}
	s.dl.Boost(token)
	reader, total, known, err := s.dl.OpenStream(r.Context(), token)
	if err != nil {
		if errors.Is(err, download.ErrStreamNoTask) {
			http.Error(w, "下载任务尚未开始", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer reader.Close()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		if known {
			w.Header().Set("Content-Length", itoa64(total))
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	if known {
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, token+".mp4", time.Now(), reader)
		return
	}
	// HLS often has no final Content-Length until ffmpeg exits. Serve a
	// chunked MP4 from the beginning; seeking becomes available only after the
	// download completes.
	w.Header().Set("Accept-Ranges", "none")
	w.WriteHeader(http.StatusOK)
	buf := make([]byte, 128*1024)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		if readErr != nil {
			return
		}
	}
}

func itoa64(v int64) string {
	return strconv.FormatInt(v, 10)
}

func (s *Server) serveMediaFile(w http.ResponseWriter, r *http.Request, file string) {
	f, err := os.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, stat.Name(), stat.ModTime(), f)
}

// handleMedia 提供浏览器内播放：支持 Range / HEAD，只监听回环地址，
// 并且必须带本次进程生成的 key（防止别的网页通过 localhost 探测）。
func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	key := s.mediaKey
	s.mu.RUnlock()
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("k")), []byte(key)) != 1 {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/media/")
	if !strings.HasSuffix(strings.ToLower(name), ".mp4") {
		http.NotFound(w, r)
		return
	}
	token := name[:len(name)-len(".mp4")]
	if !validToken(token) {
		http.NotFound(w, r)
		return
	}
	if s.st != nil {
		token = s.st.ResolveToken(token)
	}
	s.mu.RLock()
	file, ok := resolveFileIn(s.rows, s.index, s.paths.Content, token)
	s.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, stat.Name(), stat.ModTime(), f)
}

// resolveFileIn 在给定快照里按 token 找本地文件。
// 顺序与旧版一致：台账里的 file_path → 台账里的 file_name → 扫盘索引。
func resolveFileIn(rows []model.Row, idx scan.Index, contentDir, token string) (string, bool) {
	if row, ok := findRow(rows, token); ok {
		if row.FilePath != "" && inside(contentDir, row.FilePath) {
			if st, err := os.Stat(row.FilePath); err == nil && !st.IsDir() {
				return row.FilePath, true
			}
		}
		if row.FileName != "" {
			p := filepath.Join(contentDir, row.FileName)
			if inside(contentDir, p) {
				if st, err := os.Stat(p); err == nil && !st.IsDir() {
					return p, true
				}
			}
		}
	}
	if row, ok := findRow(rows, token); ok {
		uid := model.MediaUID(row.Source, row.SourceID, row.Token)
		keys := []string{
			strings.ToLower(token),
			strings.ToLower(uid),
			strings.ToLower(medialayout.Stem(row.Source, uid)),
			strings.ToLower(medialayout.Stem(row.Source, row.Token)),
		}
		if sid := strings.TrimSpace(row.SourceID); sid != "" {
			keys = append(keys, strings.ToLower(medialayout.Stem(row.Source, sid)))
		}
		for _, k := range keys {
			if k == "" {
				continue
			}
			if e, ok := idx.Files[k]; ok {
				return e.File, true
			}
		}
	}
	if e, ok := idx.Files[strings.ToLower(token)]; ok {
		return e.File, true
	}
	return "", false
}
