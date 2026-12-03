package api

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

// stageRows 把抓取结果写入待入库，不修改台账。
func (s *Server) stageRows(rows []model.Row, kind, batchID, batchName, chartID, chartKey string) (staged, skipped int, err error) {
	items, skipped, err := s.stageInboxItems(rows, kind, batchID, batchName, chartID, chartKey)
	return len(items), skipped, err
}

func (s *Server) stageInboxItems(rows []model.Row, kind, batchID, batchName, chartID, chartKey string) (saved []model.InboxItem, skipped int, err error) {
	if batchID == "" {
		batchID = time.Now().Format("20060102-150405")
	}
	items := make([]model.InboxItem, 0, len(rows))
	for _, row := range rows {
		token := strings.TrimSpace(row.Token)
		pageURL := strings.TrimSpace(row.PageURL)
		mediaURL := strings.TrimSpace(row.URL)
		if token == "" || (pageURL == "" && mediaURL == "") {
			skipped++
			continue
		}
		if _, exists, _ := s.st.GetRow(token); exists {
			skipped++
			continue
		}
		if row.UID == "" {
			row.UID = model.MediaUID(row.Source, row.SourceID, token)
		}
		raw, _ := json.Marshal(row)
		items = append(items, model.InboxItem{
			Kind: kind, BatchID: batchID, BatchName: batchName,
			URL: pageURL, PageURL: pageURL, MediaURL: mediaURL,
			Source: row.Source, SourceID: row.SourceID, Engine: row.Engine, Origin: row.Origin,
			ChartID: chartID, ChartKey: chartKey, Rank: row.Rank,
			Title: row.Title, CoverURL: row.CoverURL, Duration: row.Duration, Seconds: row.Seconds,
			Token: token, UID: row.UID, Mode: row.DownloadKind,
			Status: "pending", RowJSON: string(raw),
		})
	}
	if len(items) == 0 {
		return nil, skipped, nil
	}
	saved, err = s.st.UpsertInboxItems(items)
	if err != nil {
		return nil, skipped, err
	}
	for _, it := range saved {
		if it.UID != "" {
			_ = s.st.EnsureCoverAsset(it.UID, it.CoverURL, "remote")
		}
	}
	select {
	case s.coverWake <- struct{}{}:
	default:
	}
	return saved, skipped, nil
}
