package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func (s *Server) handleInbox(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, total, err := s.st.ListInboxItems(store.InboxFilter{
		Status: q.Get("status"), Kind: q.Get("kind"), Source: q.Get("source"),
		ChartID: q.Get("chartId"), Query: q.Get("q"), Offset: offset, Limit: limit,
	})
	if err != nil {
		bad(w, err.Error())
		return
	}
	if items == nil {
		items = []model.InboxItem{}
	}
	s.populateInboxCovers(items)
	tokens := make([]string, 0, len(items))
	for _, it := range items {
		tokens = append(tokens, it.Token)
	}
	if states, err := s.st.TokenMediaStates(tokens); err == nil {
		for i := range items {
			st := states[items[i].Token]
			items[i].DownloadState = st.DownloadState
			switch {
			case st.HasFile:
				items[i].FileState = "present"
			case st.InLibrary:
				items[i].FileState = "missing"
			default:
				items[i].FileState = "none"
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items, "total": total})
}

func (s *Server) handleChartInboxStatus(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	id := r.PathValue("id")
	snap, ok, err := s.rank.Latest(id)
	if err != nil {
		bad(w, err.Error())
		return
	}
	var entries []model.RankEntry
	if ok {
		entries = snap.Entries
	}
	statuses, counts, err := s.chartEntryStatuses(id, entries)
	if err != nil {
		bad(w, err.Error())
		return
	}
	facets := chartEntryFacetsFor(entries, statuses, chartEntryFilter{})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "statuses": statuses, "counts": counts, "facets": facets,
	})
}

// chartEntryStatuses combines inbox, library, recycle-bin and permanent-deletion
// state for the tokens in one chart snapshot. Both the status map and the counts
// are scoped to the snapshot entries: historical inbox rows for tokens that are
// no longer ranked must not affect the numbers shown above the table.
func (s *Server) chartEntryStatuses(chartID string, entries []model.RankEntry) (map[string]string, map[string]int, error) {
	tokens := make([]string, 0, len(entries))
	uids := make([]string, 0, len(entries))
	for _, entry := range entries {
		tokens = append(tokens, entry.Token)
		uids = append(uids, entry.UID)
	}
	statuses, err := s.st.InboxStatusForChartTokens(chartID, tokens)
	if err != nil {
		return nil, nil, err
	}
	if len(tokens) == 0 {
		return statuses, chartEntryCounts(entries, statuses), nil
	}
	if present, err := s.st.ExistingTokens(tokens); err == nil {
		for token := range present {
			statuses[token] = "added"
		}
	}
	if states, err := s.st.TokenMediaStates(tokens); err == nil {
		for token, state := range states {
			if !state.InLibrary {
				continue
			}
			switch {
			case state.HasFile:
				statuses[token] = "downloaded"
			case state.DownloadState == "failed":
				statuses[token] = "download_failed"
			case state.DownloadState == "queued" || state.DownloadState == "downloading":
				statuses[token] = "downloading"
			default:
				statuses[token] = "added"
			}
		}
	}
	if lifecycle, err := s.st.TokenLifecycle(tokens, uids); err == nil {
		for token, status := range lifecycle {
			if status == "deleted" {
				statuses[token] = "deleted"
			} else if status == "recycled" {
				statuses[token] = "recycled"
			}
		}
	}
	// Recompute after the library/lifecycle overlays so counts always match the
	// final per-entry status used by the list.
	counts := chartEntryCounts(entries, statuses)
	return statuses, counts, nil
}

// chartEntryCounts counts resolved statuses over the snapshot entries only.
func chartEntryCounts(entries []model.RankEntry, statuses map[string]string) map[string]int {
	counts := map[string]int{}
	for _, entry := range entries {
		status := statuses[entry.Token]
		if status == "" {
			status = "new"
		}
		counts[status]++
	}
	return counts
}

func (s *Server) handleInboxChartCounts(w http.ResponseWriter, r *http.Request) {
	counts, err := s.st.InboxChartCounts()
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "counts": counts})
}

func (s *Server) handleInboxSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := s.st.InboxSummary()
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "summary": summary})
}

func (s *Server) handleInboxApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs      []int64 `json:"ids"`
		Download bool    `json:"download"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.IDs) == 0 {
		bad(w, "ids 为空")
		return
	}
	if len(body.IDs) > 500 {
		bad(w, "单次最多入库 500 条")
		return
	}
	items, err := s.st.GetInboxItems(body.IDs)
	if err != nil {
		bad(w, err.Error())
		return
	}
	applied, skipped, failed, needsResolve, appliedTokens, err := s.applyInboxItems(items)
	if err != nil {
		bad(w, "入库失败: "+err.Error())
		return
	}
	if needsResolve == nil {
		needsResolve = []int64{}
	}
	queued, downloadFailed := 0, 0
	if body.Download && len(appliedTokens) > 0 {
		res := s.enqueueDownloadTokens(appliedTokens, "", "", nil)
		queued = res.Started
		downloadFailed = len(res.Errors)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "applied": applied, "skipped": skipped, "failed": failed,
		"needsResolve": needsResolve, "queued": queued, "downloadFailed": downloadFailed,
	})
}

// applyInboxItems merges a batch in memory, then writes items and inbox statuses
// in one database transaction. Nothing is mutated in memory until the commit
// succeeds, so a failed write cannot leave an item imported but inbox pending.
func (s *Server) applyInboxItems(items []model.InboxItem) (applied, skipped, failed int, needsResolve []int64, appliedTokens []string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Format("2006-01-02 15:04:05")
	idx := make(map[string]int, len(s.rows))
	for i := range s.rows {
		idx[strings.ToLower(s.rows[i].Token)] = i
	}
	dirty := make([]model.Row, 0, len(items))
	statuses := make(map[int64]string, len(items))
	changed := make(map[int]model.Row)
	var addedRows []model.Row
	addedTokens := make([]string, 0, len(items))

	for _, it := range items {
		if it.Status != "pending" {
			skipped++
			continue
		}
		if strings.TrimSpace(it.RowJSON) == "" {
			needsResolve = append(needsResolve, it.ID)
			continue
		}
		var row model.Row
		if err := json.Unmarshal([]byte(it.RowJSON), &row); err != nil {
			statuses[it.ID] = "failed"
			failed++
			continue
		}
		token := strings.TrimSpace(row.Token)
		key := strings.ToLower(token)
		if token == "" || strings.TrimSpace(row.URL) == "" {
			statuses[it.ID] = "ignored"
			skipped++
			continue
		}
		if _, deleted := s.deleted[key]; deleted {
			statuses[it.ID] = "ignored"
			skipped++
			continue
		}
		if uid := model.MediaUID(row.Source, row.SourceID, token); uid != "" {
			if _, deleted := s.deleted[strings.ToLower(uid)]; deleted {
				statuses[it.ID] = "ignored"
				skipped++
				continue
			}
		}
		if i, ok := idx[key]; ok {
			if s.rows[i].Status == "recycled" {
				statuses[it.ID] = "ignored"
				skipped++
				continue
			}
			merged := s.rows[i]
			mergeScraped(&merged, row, now)
			changed[i] = merged
			dirty = append(dirty, merged)
			statuses[it.ID] = "added"
			appliedTokens = append(appliedTokens, merged.Token)
			applied++
			continue
		}
		row.Status = "new"
		if row.UID == "" {
			row.UID = model.MediaUID(row.Source, row.SourceID, row.Token)
		}
		if row.FirstSeen == "" {
			row.FirstSeen = now
		}
		row.LastSeen = now
		addedRows = append(addedRows, row)
		addedTokens = append(addedTokens, row.Token)
		appliedTokens = append(appliedTokens, row.Token)
		dirty = append(dirty, row)
		statuses[it.ID] = "added"
		applied++
	}

	if len(statuses) > 0 {
		if err := s.st.ApplyInboxBatch(dirty, statuses); err != nil {
			return 0, 0, 0, nil, nil, err
		}
	}
	for i, row := range changed {
		s.rows[i] = row
	}
	for i, row := range addedRows {
		s.rows = append(s.rows, row)
		if row.UID != "" {
			s.uids.Store(row.Token, row.UID)
		}
		idx[strings.ToLower(addedTokens[i])] = len(s.rows) - 1
	}
	if len(dirty) > 0 {
		s.rev++
		s.rowsRev++
		for _, row := range dirty {
			uid := s.coverUID(row)
			if uid != "" {
				_ = s.st.EnsureCoverAsset(uid, row.CoverURL, "remote")
			}
		}
		select {
		case s.coverWake <- struct{}{}:
		default:
		}
	}
	return applied, skipped, failed, needsResolve, appliedTokens, nil
}

func (s *Server) handleInboxStatus(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int64 `json:"ids"`
		Status string  `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.IDs) == 0 {
		bad(w, "ids 为空")
		return
	}
	switch body.Status {
	case "pending", "ignored", "failed":
	default:
		bad(w, "不允许手动设置这个状态")
		return
	}
	if err := s.st.SetInboxStatus(body.IDs, body.Status); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleInboxDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.IDs) == 0 {
		bad(w, "ids 为空")
		return
	}
	if err := s.st.DeleteInboxItems(body.IDs); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// legacy linkgrabber aliases keep old scripts working while the UI moves to /api/inbox.
func (s *Server) handleLinkCandidates(w http.ResponseWriter, r *http.Request) {
	s.handleInbox(w, r)
}

func (s *Server) handleLinkCandidateStatus(w http.ResponseWriter, r *http.Request) {
	s.handleInboxStatus(w, r)
}

func (s *Server) handleLinkCandidateDelete(w http.ResponseWriter, r *http.Request) {
	s.handleInboxDelete(w, r)
}
