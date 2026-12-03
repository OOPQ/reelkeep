package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
)

type chartIngestResult struct {
	Applied        int     `json:"applied"`
	Skipped        int     `json:"skipped"`
	Failed         int     `json:"failed"`
	NeedsResolve   []int64 `json:"needsResolve"`
	Queued         int     `json:"queued"`
	DownloadFailed int     `json:"downloadFailed"`
}

// chartEntryActionable 判断榜单条目是否还值得进入采集箱/媒体库。
// 已入库、已下载、已忽略、回收站和永久删除的条目不再重复处理。
func chartEntryActionable(status string) bool {
	return status == "" || status == "new" || status == "failed"
}

// stageChart 只把新快照加入采集箱，不写媒体库；供 autoMode=inbox 使用。
func (s *Server) stageChart(id string, limit int) (staged, skipped int, err error) {
	chart, ok, err := s.rank.Chart(id)
	if err != nil || !ok {
		return 0, 0, errors.New("榜单不存在")
	}
	snap, ok, err := s.rank.Latest(id)
	if err != nil || !ok || snap.Status != "ok" {
		return 0, 0, errors.New("榜单还没有可用的快照")
	}
	statuses, _, err := s.chartEntryStatuses(id, snap.Entries)
	if err != nil {
		return 0, 0, err
	}
	rows := make([]model.Row, 0, limit)
	for _, e := range snap.Entries {
		if !chartEntryActionable(statuses[e.Token]) {
			skipped++
			continue
		}
		if len(rows) >= limit {
			break
		}
		row, ok := rankpkg.EntryRow(e, chart.Engine)
		if ok {
			rows = append(rows, row)
		}
	}
	staged, stageSkipped, err := s.stageRows(rows, "chart", "chart:"+id, chart.Name, id, chart.ChartKey)
	return staged, skipped + stageSkipped, err
}

// runChartAuto 在抓取产生新快照后按榜单策略处理；失败只记录，不影响快照。
func (s *Server) runChartAuto(chart model.RankChart) {
	if chart.AutoMode != "inbox" && chart.AutoMode != "download" {
		return
	}
	const limit = 50
	switch chart.AutoMode {
	case "inbox":
		staged, skipped, err := s.stageChart(chart.ID, limit)
		if err != nil {
			s.logbuf.Add("chart", "自动加入采集箱失败: "+err.Error())
			return
		}
		s.logbuf.Add("chart", "自动加入采集箱 "+itoa(staged)+" 条，跳过 "+itoa(skipped)+" 条")
	case "download":
		res, err := s.ingestChart(chart.ID, limit, true)
		if err != nil {
			s.logbuf.Add("chart", "自动入库并下载失败: "+err.Error())
			return
		}
		s.logbuf.Add("chart", "自动入库 "+itoa(res.Applied)+" 条，入队 "+itoa(res.Queued)+" 条")
	}
}

// handleChartIngest 把榜单快照直接写入媒体库，并可立即加入下载队列。
// handleChartIgnore 忽略/恢复一条尚未入库的榜单条目。
// 复用采集箱的 ignored 状态，这样重新抓取时能被 chartEntryActionable 自动跳过。
func (s *Server) handleChartIgnore(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil {
		bad(w, "榜单服务未启用")
		return
	}
	var body struct {
		Token string `json:"token"`
		Undo  bool   `json:"undo"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Token) == "" {
		bad(w, "token 必填")
		return
	}
	id := r.PathValue("id")
	entry, ok, err := s.rank.Entry(id, body.Token)
	if err != nil || !ok {
		bad(w, "榜单里没有这个条目")
		return
	}
	chart, _, _ := s.rank.Chart(id)
	row, ok := rankpkg.EntryRow(entry, chart.Engine)
	if !ok {
		bad(w, "榜单条目无法转换")
		return
	}
	items, skipped, err := s.stageInboxItems([]model.Row{row}, "chart", "chart:"+id, chart.Name, id, chart.ChartKey)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if len(items) == 0 {
		if skipped > 0 {
			bad(w, "条目已入库，不能标记为忽略")
			return
		}
		bad(w, "没有可整理的条目")
		return
	}
	status := "ignored"
	if body.Undo {
		status = "pending"
	}
	if err := s.st.SetInboxStatus([]int64{items[0].ID}, status); err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": !body.Undo})
}

func (s *Server) handleChartIngest(w http.ResponseWriter, r *http.Request) {
	if s.rank == nil || s.dl == nil {
		bad(w, "榜单或下载器未启用")
		return
	}
	var body struct {
		Limit    int    `json:"limit"`
		Token    string `json:"token"`
		Download *bool  `json:"download"`
	}
	_ = decodeJSON(r, &body)
	if body.Limit <= 0 || body.Limit > 200 {
		body.Limit = 20
	}
	download := true
	if body.Download != nil {
		download = *body.Download
	}
	id := r.PathValue("id")
	if strings.TrimSpace(body.Token) != "" {
		res, err := s.ingestChartEntry(id, body.Token, download)
		if err != nil {
			bad(w, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
		return
	}
	res, err := s.ingestChart(id, body.Limit, download)
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

// ingestChart 是手动“入库并下载”和抓取后自动处理的唯一实现。
func (s *Server) ingestChart(id string, limit int, download bool) (chartIngestResult, error) {
	var out chartIngestResult
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	chart, ok, err := s.rank.Chart(id)
	if err != nil || !ok || chart.Hidden || chart.Deleted {
		return out, errors.New("榜单不存在")
	}
	snap, ok, err := s.rank.Latest(id)
	if err != nil || !ok {
		return out, errors.New("榜单还没有快照")
	}
	if snap.Status != "ok" {
		return out, errors.New("最近一次榜单抓取失败，先重新抓取")
	}
	statuses, _, err := s.chartEntryStatuses(id, snap.Entries)
	if err != nil {
		return out, err
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	rows := make([]model.Row, 0, limit)
	for _, e := range snap.Entries {
		if !chartEntryActionable(statuses[e.Token]) {
			out.Skipped++
			continue
		}
		if len(rows) >= limit {
			break
		}
		row, ok := rankpkg.EntryRow(e, chart.Engine)
		if !ok {
			continue
		}
		row.FirstSeen = now
		row.LastSeen = now
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return out, errors.New("榜单没有新的可处理条目")
	}
	items, stagedSkipped, err := s.stageInboxItems(rows, "chart", "chart:"+id, chart.Name, id, chart.ChartKey)
	if err != nil {
		return out, err
	}
	applied, skipped, failed, needsResolve, appliedTokens, err := s.applyInboxItems(items)
	if err != nil {
		return out, errors.New("入库失败: " + err.Error())
	}
	if needsResolve == nil {
		needsResolve = []int64{}
	}
	tokens := append([]string{}, appliedTokens...)
	tokens = append(tokens, s.existingMissingDownloads(snap.Entries, tokens)...)
	queued, downloadFailed := 0, 0
	if download {
		res := s.enqueueDownloadTokens(tokens, "", "", nil)
		queued = res.Started
		downloadFailed = len(res.Errors)
	}
	return chartIngestResult{
		Applied: applied, Skipped: out.Skipped + skipped + stagedSkipped, Failed: failed,
		NeedsResolve: needsResolve, Queued: queued, DownloadFailed: downloadFailed,
	}, nil
}

// ingestChartEntry 处理单条榜单条目的“入库并下载”；重复调用同样幂等。
func (s *Server) ingestChartEntry(id, token string, download bool) (chartIngestResult, error) {
	var out chartIngestResult
	chart, ok, err := s.rank.Chart(id)
	if err != nil || !ok || chart.Hidden || chart.Deleted {
		return out, errors.New("榜单不存在")
	}
	entry, ok, err := s.rank.Entry(id, token)
	if err != nil || !ok {
		return out, errors.New("榜单里没有这个条目")
	}
	row, ok := rankpkg.EntryRow(entry, chart.Engine)
	if !ok {
		return out, errors.New("榜单条目无法转换")
	}
	items, stagedSkipped, err := s.stageInboxItems([]model.Row{row}, "chart", "chart:"+id, chart.Name, id, chart.ChartKey)
	if err != nil {
		return out, err
	}
	applied, skipped, failed, needsResolve, appliedTokens, err := s.applyInboxItems(items)
	if err != nil {
		return out, errors.New("入库失败: " + err.Error())
	}
	tokens := append([]string{}, appliedTokens...)
	tokens = append(tokens, s.existingMissingDownloads([]model.RankEntry{entry}, tokens)...)
	queued, downloadFailed := 0, 0
	if download && len(tokens) > 0 {
		res := s.enqueueDownloadTokens(tokens, "", "", nil)
		queued = res.Started
		downloadFailed = len(res.Errors)
	}
	return chartIngestResult{
		Applied: applied, Skipped: out.Skipped + skipped + stagedSkipped, Failed: failed,
		NeedsResolve: needsResolve, Queued: queued, DownloadFailed: downloadFailed,
	}, nil
}

// existingMissingDownloads 找出已在媒体库但没有文件、且没有活动任务的 token。
// 用于“入库并下载”对已入库但未下载条目的补下载。
func (s *Server) existingMissingDownloads(entries []model.RankEntry, exclude []string) []string {
	tokens := make([]string, 0, len(entries))
	seen := make(map[string]bool, len(entries)+len(exclude))
	for _, token := range exclude {
		seen[strings.ToLower(token)] = true
	}
	for _, e := range entries {
		token := strings.TrimSpace(e.Token)
		if token == "" || seen[strings.ToLower(token)] {
			continue
		}
		seen[strings.ToLower(token)] = true
		tokens = append(tokens, token)
	}
	states, err := s.st.TokenMediaStates(tokens)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		st := states[token]
		if !st.InLibrary || st.HasFile {
			continue
		}
		if st.DownloadState == "queued" || st.DownloadState == "downloading" {
			continue
		}
		out = append(out, token)
	}
	return out
}
