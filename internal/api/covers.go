package api

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

func (s *Server) coverRefFor(token string, asset model.CoverRef) *model.CoverRef {
	if asset.State == "" {
		asset.State = "unavailable"
	}
	if asset.State == "ready" {
		path := filepath.Join(s.paths.Covers, asset.UID+".jpg")
		if _, err := os.Stat(path); err != nil {
			path = s.coverPath(token)
		}
		if st, err := os.Stat(path); err != nil || st.Size() <= 1024 {
			asset.State = "retry"
			asset.Error = "封面文件不存在"
		} else if asset.Version == "" {
			asset.Version = fileVersion(path)
		}
	}
	return &asset
}

func (s *Server) populateRowCovers(rows []model.Row) {
	if len(rows) == 0 {
		return
	}
	uids := make([]string, 0, len(rows))
	for i := range rows {
		uids = append(uids, s.coverUID(rows[i]))
	}
	assets, err := s.st.CoverAssets(uids)
	if err != nil {
		return
	}
	for i := range rows {
		uid := s.coverUID(rows[i])
		a, ok := assets[uid]
		ref := model.CoverRef{UID: uid, State: "queued"}
		if ok {
			ref.State = a.State
			ref.Version = a.Version
			ref.Error = a.LastError
		} else if rows[i].CoverURL == "" {
			ref.State = "unavailable"
		}
		rows[i].Cover = s.coverRefFor(rows[i].Token, ref)
	}
}

func (s *Server) populateInboxCovers(items []model.InboxItem) {
	if len(items) == 0 {
		return
	}
	uids := make([]string, 0, len(items))
	for i := range items {
		uid := strings.TrimSpace(items[i].UID)
		if uid == "" {
			uid = model.MediaUID(items[i].Source, items[i].SourceID, items[i].Token)
			items[i].UID = uid
		}
		uids = append(uids, uid)
	}
	assets, err := s.st.CoverAssets(uids)
	if err != nil {
		return
	}
	for i := range items {
		uid := items[i].UID
		a, ok := assets[uid]
		ref := model.CoverRef{UID: uid, State: "queued"}
		if ok {
			ref.State = a.State
			ref.Version = a.Version
			ref.Error = a.LastError
		} else if items[i].CoverURL == "" {
			ref.State = "unavailable"
		}
		items[i].Cover = s.coverRefFor(items[i].Token, ref)
	}
}
