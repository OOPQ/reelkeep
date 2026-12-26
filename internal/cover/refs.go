package cover

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

// RefFor 把封面资产状态投影成条目上的 CoverRef；文件缺失时降级为 retry。
func (s *Service) RefFor(token string, asset model.CoverRef) *model.CoverRef {
	if asset.State == "" {
		asset.State = "unavailable"
	}
	if asset.State == "ready" {
		path := filepath.Join(s.d.CoversDir, asset.UID+".jpg")
		if _, err := os.Stat(path); err != nil {
			path = s.CoverPath(token)
		}
		if st, err := os.Stat(path); err != nil || st.Size() <= 1024 {
			asset.State = "retry"
			asset.Error = "封面文件不存在"
		} else if asset.Version == "" {
			asset.Version = FileVersion(path)
		}
	}
	return &asset
}

// PopulateRowCovers 为一批条目批量补全封面状态。
func (s *Service) PopulateRowCovers(rows []model.Row) {
	if len(rows) == 0 || s.d.Store == nil {
		return
	}
	uids := make([]string, 0, len(rows))
	for i := range rows {
		uids = append(uids, CoverUID(rows[i]))
	}
	assets, err := s.d.Store.CoverAssets(uids)
	if err != nil {
		return
	}
	for i := range rows {
		uid := CoverUID(rows[i])
		a, ok := assets[uid]
		ref := model.CoverRef{UID: uid, State: "queued"}
		if ok {
			ref.State = a.State
			ref.Version = a.Version
			ref.Error = a.LastError
		} else if rows[i].CoverURL == "" {
			ref.State = "unavailable"
		}
		rows[i].Cover = s.RefFor(rows[i].Token, ref)
	}
}

// PopulateInboxCovers 为收件箱候选批量补全封面状态。
func (s *Service) PopulateInboxCovers(items []model.InboxItem) {
	if len(items) == 0 || s.d.Store == nil {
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
	assets, err := s.d.Store.CoverAssets(uids)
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
		items[i].Cover = s.RefFor(items[i].Token, ref)
	}
}
