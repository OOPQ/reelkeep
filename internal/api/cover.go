package api

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/OOPQ/reelkeep/internal/cover"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/web"
)

func (s *Server) handleCover(w http.ResponseWriter, r *http.Request) {
	tk := r.URL.Query().Get("token")
	full := r.URL.Query().Get("full") == "1"
	if !validToken(tk) {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	var candidates []string
	if !full {
		candidates = append(candidates, s.thumbPath(tk), s.legacyThumbPath(tk))
	}
	candidates = append(candidates, s.coverPath(tk), s.legacyCoverPath(tk))
	if _, err := os.Stat(s.coverPath(tk)); err == nil {
		_ = os.Remove(s.coverPath(tk) + ".missing")
	}
	// 用户指定了「用时间轴快照当封面」时优先
	if name := s.readCoverMap()[tk]; name != "" {
		p := filepath.Join(s.paths.Snapshots, name)
		if strings.HasPrefix(name, tk+"_") && inside(s.paths.Snapshots, p) {
			if b, err := os.ReadFile(p); err == nil {
				writeCoverBytes(w, b)
				return
			}
		}
	}
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil {
			writeCoverBytes(w, b)
			return
		}
	}
	// 抓取只存了 cover_url；第一次打开时按需下载并缓存，默认走系统代理。
	row, ok := s.rowByToken(tk)
	if !ok {
		row, ok = s.rowByUID(tk)
	}
	if !ok || row.CoverURL == "" {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	u, err := url.Parse(row.CoverURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	uid := s.coverUID(row)
	if _, err := os.Stat(s.coverPath(tk) + ".missing"); err == nil {
		// Legacy tombstone: opening the cover is an explicit retry request.
		_ = os.Remove(s.coverPath(tk) + ".missing")
		if s.st != nil {
			_ = s.st.RetryCoverAsset(uid)
		}
		go s.EnqueueCoverTask(tk, row.CoverURL)
		writeCoverPlaceholder(w)
		return
	}
	if s.st != nil && uid != "" {
		if asset, ok, _ := s.st.CoverAsset(uid); ok {
			if asset.State == "ready" {
				_ = s.st.SetCoverAssetState(uid, "retry", "", "封面文件不存在", asset.Attempts)
			} else if asset.State == "failed" || asset.State == "unavailable" {
				_ = s.st.RetryCoverAsset(uid)
			}
		}
	}
	// 封面缺失时不能在这个同源请求里同步下载，也不能 302 到可能超时的远端：
	// 浏览器会一直保留这个图片请求，占满同源连接，拖死 /media 和关闭按钮。
	go s.EnqueueCoverTask(tk, row.CoverURL)
	writeCoverPlaceholder(w)
}

func writeCoverBytes(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "image/jpeg")
	// 封面地址带 ?c=版本号，可放心让浏览器缓存，减少上一项/下一项的重复加载。
	w.Header().Set("Cache-Control", "private, max-age=600")
	_, _ = w.Write(b)
}

var coverPlaceholder, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")

func writeCoverPlaceholder(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Cover-Placeholder", "1")
	_, _ = w.Write(coverPlaceholder)
}

func (s *Server) rowByToken(tk string) (model.Row, bool) {
	if s.st != nil {
		tk = s.st.ResolveToken(tk)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.rows {
		if s.rows[i].Token == tk {
			return s.rows[i], true
		}
	}
	return model.Row{}, false
}

func (s *Server) rowByUID(uid string) (model.Row, bool) {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return model.Row{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.rows {
		if s.coverUID(s.rows[i]) == uid {
			return s.rows[i], true
		}
	}
	return model.Row{}, false
}

func (s *Server) handleLogo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(web.Logo())
}

// 以下是对 internal/cover.Service 的薄封装，供 api 内其他文件与测试沿用原有调用方式。
// 封面业务逻辑（路径规则、下载/抽帧、任务队列、状态投影）都在 internal/cover。

func (s *Server) coverPath(token string) string           { return s.covers.CoverPath(token) }
func (s *Server) thumbPath(token string) string           { return s.covers.ThumbPath(token) }
func (s *Server) legacyCoverPath(token string) string     { return s.covers.LegacyCoverPath(token) }
func (s *Server) legacyThumbPath(token string) string     { return s.covers.LegacyThumbPath(token) }
func (s *Server) hasCover(token string) bool              { return s.covers.HasCover(token) }
func (s *Server) makeThumb(token, coverPath string)       { s.covers.MakeThumb(token, coverPath) }
func (s *Server) coverUID(row model.Row) string           { return cover.CoverUID(row) }
func (s *Server) saveCover(token string, b []byte) error  { return s.covers.SaveCover(token, b) }
func (s *Server) makeLocalCover(video, dest string) bool  { return s.covers.MakeLocalCover(video, dest) }
func (s *Server) readCoverMap() map[string]string         { return s.covers.ReadCoverMap() }
func (s *Server) writeCoverMap(m map[string]string) error { return s.covers.WriteCoverMap(m) }

// fileVersion 兼容旧调用点：取封面文件内容哈希作为缓存版本。
func fileVersion(path string) string { return cover.FileVersion(path) }

func (s *Server) fetchImage(ctx context.Context, rawURL string) ([]byte, error) {
	return s.covers.FetchImage(ctx, rawURL)
}

func (s *Server) fetchImageWithReferer(ctx context.Context, rawURL, referer string) ([]byte, error) {
	return s.covers.FetchImageWithReferer(ctx, rawURL, referer)
}

func (s *Server) EnqueueCoverTask(token, coverURL string) { s.covers.Enqueue(token, coverURL) }
func (s *Server) StartCoverWorker(ctx context.Context)    { s.covers.Start(ctx) }
func (s *Server) StopCoverWorker()                        { s.covers.Stop() }

func (s *Server) coverRefFor(token string, asset model.CoverRef) *model.CoverRef {
	return s.covers.RefFor(token, asset)
}

func (s *Server) populateRowCovers(rows []model.Row)          { s.covers.PopulateRowCovers(rows) }
func (s *Server) populateInboxCovers(items []model.InboxItem) { s.covers.PopulateInboxCovers(items) }
