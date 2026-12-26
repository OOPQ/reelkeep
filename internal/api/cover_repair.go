package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/source"
)

func (s *Server) ffmpegPath() string {
	s.mu.RLock()
	ff := strings.TrimSpace(s.settings.FFmpegPath)
	s.mu.RUnlock()
	return proc.FindFFmpeg(ff)
}

func (s *Server) handleCoversRepair(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Limit     int  `json:"limit"`
		Local     bool `json:"local"`
		LocalOnly bool `json:"localOnly"`
	}
	_ = decodeJSON(r, &body)
	limit := body.Limit
	if limit <= 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}

	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	s.mu.RUnlock()

	fixed, localFixed, failed, dead, scanned := 0, 0, 0, 0, 0

	// 1) 本地有视频、没封面：抽一帧（最多 3 个，避免占满请求）
	localCap := 3
	if body.Limit > 0 && body.Limit < localCap {
		localCap = body.Limit
	}
	for i := range rows {
		if localCap <= 0 {
			break
		}
		row := &rows[i]
		if row.FileName == "" || row.Token == "" || s.hasCover(row.Token) {
			continue
		}
		if _, err := os.Stat(row.FilePath); err != nil {
			continue
		}
		localCap--
		scanned++
		if s.makeLocalCover(row.FilePath, s.coverPath(row.Token)) {
			s.makeThumb(row.Token, s.coverPath(row.Token))
			if uid := s.coverUID(*row); uid != "" && s.st != nil {
				if st, err := os.Stat(s.coverPath(row.Token)); err == nil {
					_ = s.st.SetCoverAssetReady(uid, fileVersion(s.coverPath(row.Token)), s.coverPath(row.Token), "image/jpeg", st.Size())
				}
			}
			fixed++
			localFixed++
		} else {
			failed++
		}
	}

	// 2) 远程补封面
	if !body.LocalOnly {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		for i := range rows {
			if scanned >= limit {
				break
			}
			row := &rows[i]
			if row.Token == "" || s.hasCover(row.Token) {
				continue
			}
			if row.CoverURL == "" && row.FileName == "" {
				continue
			}
			scanned++
			coverURL := row.CoverURL
			if coverURL == "" {
				if src, ok := s.reg.Get(row.Source); ok {
					if c, ok := src.(source.Coverer); ok {
						u, err := c.Cover(ctx, *row)
						if err == nil {
							coverURL = u
						}
					}
				}
			}
			if coverURL == "" {
				_ = os.WriteFile(s.coverPath(row.Token)+".missing", nil, 0o644)
				dead++
				continue
			}
			b, err := s.fetchImageWithReferer(ctx, coverURL, row.PageURL)
			if err != nil {
				if strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "410") {
					_ = os.WriteFile(s.coverPath(row.Token)+".missing", nil, 0o644)
					dead++
				} else {
					failed++
				}
				continue
			}
			if len(b) <= 1024 {
				_ = os.WriteFile(s.coverPath(row.Token)+".missing", nil, 0o644)
				dead++
				continue
			}
			if err := os.MkdirAll(s.paths.Covers, 0o755); err != nil {
				failed++
				continue
			}
			tmp := s.coverPath(row.Token) + ".tmp"
			if err := os.WriteFile(tmp, b, 0o644); err != nil {
				failed++
				continue
			}
			if err := os.Rename(tmp, s.coverPath(row.Token)); err != nil {
				failed++
				continue
			}
			s.makeThumb(row.Token, s.coverPath(row.Token))
			fixed++
		}
	}
	if fixed > 0 {
		s.BumpCover()
		s.Bump(false)
	}
	s.logbuf.Add("cover", fmt.Sprintf("封面修复：新增 %d（本地 %d），失败 %d，标记缺失 %d", fixed, localFixed, failed, dead))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "fixed": fixed, "local": localFixed, "failed": failed,
		"missing": dead, "scanned": scanned,
	})
}
