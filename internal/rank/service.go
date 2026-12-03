package rank

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

type Request struct {
	Period      string
	Pages       int
	Limit       int
	Skip        int
	Incremental bool
	KnownTokens map[string]bool
	StopAfter   int
	Cursor      string
}

type Fetcher interface {
	Fetch(ctx context.Context, chart model.RankChart, req Request) ([]model.RankEntry, error)
}

type ChartInfo struct {
	Chart       model.RankChart     `json:"chart"`
	Latest      *model.RankSnapshot `json:"latest,omitempty"`
	Providers   []string            `json:"providers,omitempty"`
	SourceLabel string              `json:"sourceLabel,omitempty"`
	// PageURL 是给人看的榜单页面；由 api 层按引擎/解析器推导，不写入数据库。
	PageURL string `json:"pageUrl,omitempty"`
}

type DiffEntry struct {
	Token    string `json:"token"`
	Title    string `json:"title,omitempty"`
	FromRank int    `json:"fromRank,omitempty"`
	ToRank   int    `json:"toRank,omitempty"`
	Change   int    `json:"change,omitempty"`
	Status   string `json:"status"` // new | up | down | out | same
}

type Diff struct {
	ChartID string      `json:"chartId"`
	From    int64       `json:"from"`
	To      int64       `json:"to"`
	Entries []DiffEntry `json:"entries"`
}

type Service struct {
	st       *store.Store
	mu       sync.RWMutex
	fetchers map[string]Fetcher
}

func New(st *store.Store) *Service {
	return &Service{st: st, fetchers: map[string]Fetcher{}}
}

func (s *Service) Register(engine string, f Fetcher) {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if engine == "" || f == nil {
		return
	}
	s.mu.Lock()
	s.fetchers[engine] = f
	s.mu.Unlock()
}

func (s *Service) EnsureCharts(charts []model.RankChart) error {
	for _, c := range charts {
		if old, ok, err := s.st.GetRankChart(c.ID); err != nil {
			return err
		} else if ok {
			// 已存在的榜单只更新定义，保留用户启停/收藏/删除状态。
			c.Enabled = old.Enabled
			c.Favorite = old.Favorite
			c.Hidden = old.Hidden
			c.Deleted = old.Deleted
			c.AutoMode = old.AutoMode
		}
		if err := s.st.SaveRankChart(c); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ListCharts() ([]ChartInfo, error) {
	charts, err := s.st.ListRankCharts()
	if err != nil {
		return nil, err
	}
	return s.chartInfos(charts), nil
}

// ListChartsIncludingDeleted 供榜单页的“已删除”标签使用。
func (s *Service) ListChartsIncludingDeleted() ([]ChartInfo, error) {
	charts, err := s.st.ListRankChartsIncludingDeleted()
	if err != nil {
		return nil, err
	}
	return s.chartInfos(charts), nil
}

func (s *Service) chartInfos(charts []model.RankChart) []ChartInfo {
	out := make([]ChartInfo, 0, len(charts))
	for _, c := range charts {
		info := ChartInfo{Chart: c}
		if snap, ok, err := s.st.LatestRankSnapshot(c.ID); err == nil && ok {
			providers := entryProviders(snap.Entries)
			info.Providers = providers
			info.SourceLabel = sourceLabel(c, providers)
			snap.Entries = nil
			info.Latest = &snap
		}
		if info.SourceLabel == "" {
			info.SourceLabel = c.Provider
		}
		out = append(out, info)
	}
	return out
}

func entryProviders(entries []model.RankEntry) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range entries {
		p, _, ok := identity.ParseToken(e.Token)
		if !ok || p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func sourceLabel(chart model.RankChart, providers []string) string {
	if len(providers) > 1 {
		return "混合来源 · " + chart.Engine
	}
	if len(providers) == 1 {
		name := identity.Label(providers[0])
		if name == "" {
			name = providers[0]
		}
		return name + " · " + chart.Engine
	}
	return chart.Provider
}

func (s *Service) Chart(chartID string) (model.RankChart, bool, error) {
	return s.st.GetRankChart(chartID)
}

func (s *Service) Fetch(ctx context.Context, chartID string, req Request) (model.RankSnapshot, bool, error) {
	chart, ok, err := s.st.GetRankChart(chartID)
	if err != nil {
		return model.RankSnapshot{}, false, err
	}
	if !ok || chart.Hidden {
		return model.RankSnapshot{}, false, fmt.Errorf("榜单不存在: %s", chartID)
	}
	s.mu.RLock()
	fetcher := s.fetchers[strings.ToLower(chart.Engine)]
	s.mu.RUnlock()
	if fetcher == nil {
		return model.RankSnapshot{}, false, fmt.Errorf("榜单引擎未注册: %s", chart.Engine)
	}
	if req.Period == "" {
		req.Period = chart.Period
	}
	if req.Limit <= 0 || req.Limit > 500 {
		req.Limit = 50
	}
	if req.Skip < 0 {
		req.Skip = 0
	}
	if req.Skip+req.Limit > 500 {
		return model.RankSnapshot{}, false, fmt.Errorf("单次最多抓取 500 条（含起点偏移）")
	}
	want, skip := req.Limit, req.Skip
	req.Limit = want + skip
	entries, err := fetcher.Fetch(ctx, chart, req)
	if err != nil {
		_, _ = s.st.SaveRankSnapshot(model.RankSnapshot{
			ChartID: chartID, Status: "failed", Error: err.Error(),
		})
		return model.RankSnapshot{}, false, err
	}
	if skip > 0 {
		if len(entries) <= skip {
			return model.RankSnapshot{}, false, fmt.Errorf("榜单返回的条目不足，无法从第 %d 条开始", skip+1)
		}
		entries = entries[skip:]
	}
	if req.Incremental {
		entries = trimIncremental(entries, req.KnownTokens, req.StopAfter)
	}
	entries = normalizeEntriesFrom(entries, want, skip)
	if len(entries) == 0 {
		err := fmt.Errorf("榜单没有返回条目: %s", chartID)
		_, _ = s.st.SaveRankSnapshot(model.RankSnapshot{
			ChartID: chartID, Status: "failed", Error: err.Error(),
		})
		return model.RankSnapshot{}, false, err
	}
	hash := hashEntries(entries)
	if oldHash, oldID, err := s.st.LatestRankHash(chartID); err == nil && oldHash != "" && oldHash == hash {
		if oldSnap, ok, _ := s.st.RankSnapshotByID(oldID); ok {
			return oldSnap, true, nil
		}
	}
	snap := model.RankSnapshot{
		ChartID: chartID, Status: "ok", Total: len(entries), Hash: hash, Entries: entries,
	}
	id, err := s.st.SaveRankSnapshot(snap)
	if err != nil {
		return model.RankSnapshot{}, false, err
	}
	snap.ID = id
	if snap.CapturedAt == "" {
		// SaveRankSnapshot 会用数据库默认时间；重新读取一次保证返回一致。
		if got, ok, _ := s.st.RankSnapshotByID(id); ok {
			snap = got
		}
	}
	_, _ = s.st.PruneRankSnapshots(chartID, store.DefaultSnapshotRetention)
	return snap, false, nil
}

// PruneSnapshots applies the default retention policy to all chart histories.
func (s *Service) PruneSnapshots() (int, error) {
	return s.st.PruneAllRankSnapshots(store.DefaultSnapshotRetention)
}

func (s *Service) Latest(chartID string) (model.RankSnapshot, bool, error) {
	snap, ok, err := s.st.LatestRankSnapshot(chartID)
	if err == nil && ok {
		snap.Entries = enrichEntries(snap.Entries)
	}
	return snap, ok, err
}

// enrichEntries 只补展示字段：旧快照没有封面时，从 Extra 或可推导平台补全。
func enrichEntries(entries []model.RankEntry) []model.RankEntry {
	for i := range entries {
		entries[i] = enrichEntry(entries[i])
	}
	return entries
}

func enrichEntry(e model.RankEntry) model.RankEntry {
	if strings.TrimSpace(e.CoverURL) != "" {
		return e
	}
	var extra struct {
		Thumbnail  string            `json:"thumbnail"`
		Thumbnails []ytdlp.Thumbnail `json:"thumbnails"`
	}
	if json.Unmarshal([]byte(e.Extra), &extra) == nil {
		if u := strings.TrimSpace(extra.Thumbnail); u != "" {
			e.CoverURL = u
			return e
		}
		best, area := "", 0
		for _, t := range extra.Thumbnails {
			if strings.TrimSpace(t.URL) == "" {
				continue
			}
			if t.Width*t.Height >= area {
				best, area = t.URL, t.Width*t.Height
			}
		}
		if best != "" {
			e.CoverURL = best
			return e
		}
	}
	if provider, native, ok := identity.ParseToken(e.Token); ok && native != "" {
		if provider == "youtube" && native != "" {
			e.CoverURL = "https://i.ytimg.com/vi/" + native + "/hqdefault.jpg"
		}
		// 旧自定义榜单曾把 provider 写成 ytdlp；URL 仍能识别 YouTube。
		if provider == "ytdlp" && strings.Contains(strings.ToLower(e.PageURL), "youtube.com") {
			e.CoverURL = "https://i.ytimg.com/vi/" + native + "/hqdefault.jpg"
		}
	}
	return e
}

// LatestPage 返回最近快照的分页条目和总条数。
func (s *Service) LatestPage(chartID string, offset, limit int) (model.RankSnapshot, int, bool, error) {
	snap, ok, err := s.st.LatestRankSnapshot(chartID)
	if err != nil || !ok {
		return snap, 0, ok, err
	}
	total := len(snap.Entries)
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	page, err := s.st.RankEntriesPage(snap.ID, offset, limit)
	if err != nil {
		return snap, total, true, err
	}
	snap.Entries = enrichEntries(page)
	return snap, total, true, nil
}

func (s *Service) Entry(chartID, token string) (model.RankEntry, bool, error) {
	snap, ok, err := s.st.LatestRankSnapshot(chartID)
	if err != nil || !ok {
		return model.RankEntry{}, false, err
	}
	entry, found, err := s.st.RankEntryByToken(snap.ID, token)
	if err == nil && found {
		entry = enrichEntry(entry)
	}
	return entry, found, err
}

func (s *Service) SetEnabled(chartID string, enabled bool) (model.RankChart, bool, error) {
	c, ok, err := s.st.GetRankChart(chartID)
	if err != nil || !ok || c.Hidden {
		return c, false, err
	}
	c.Enabled = enabled
	return c, true, s.st.SaveRankChart(c)
}

func (s *Service) SetFavorite(chartID string, favorite bool) (model.RankChart, bool, error) {
	c, ok, err := s.st.GetRankChart(chartID)
	if err != nil || !ok || c.Hidden {
		return c, false, err
	}
	c.Favorite = favorite
	if ok, err := s.st.SetRankChartFavorite(chartID, favorite); err != nil || !ok {
		return c, ok, err
	}
	return c, true, nil
}

func (s *Service) SetAutoMode(chartID, mode string) (model.RankChart, bool, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "off", "inbox", "download":
	default:
		return model.RankChart{}, false, fmt.Errorf("自动处理模式只支持 off/inbox/download")
	}
	c, ok, err := s.st.GetRankChart(chartID)
	if err != nil || !ok || c.Hidden {
		return c, false, err
	}
	if ok, err := s.st.SetRankChartAutoMode(chartID, mode); err != nil || !ok {
		return c, ok, err
	}
	c.AutoMode = mode
	return c, true, nil
}

func (s *Service) Delete(chartID string, purge bool) (bool, error) {
	return s.st.DeleteRankChart(chartID, purge)
}

// Restore 把已删除榜单恢复到正常列表；恢复后保持停用。
func (s *Service) Restore(chartID string) (bool, error) {
	return s.st.RestoreRankChart(chartID)
}

func (s *Service) ClearSnapshots(chartID string) error {
	return s.st.ClearRankSnapshots(chartID)
}

func (s *Service) SetSourceCharts(sourceID string, enabled *bool, hidden *bool) error {
	return s.st.UpdateSourceCharts(sourceID, enabled, hidden)
}

// DisableMissingSourceCharts 停用引用了已不存在解析器的榜单，保留快照供用户查看/删除。
func (s *Service) DisableMissingSourceCharts(allowedIDs []string) (int, error) {
	allowed := make(map[string]bool, len(allowedIDs))
	for _, id := range allowedIDs {
		allowed[strings.ToLower(strings.TrimSpace(id))] = true
	}
	charts, err := s.st.ListRankCharts()
	if err != nil {
		return 0, err
	}
	disabled := 0
	for _, c := range charts {
		if !strings.EqualFold(c.Engine, "rule") || c.SourceID == "" || allowed[strings.ToLower(c.SourceID)] {
			continue
		}
		if !c.Enabled {
			continue
		}
		c.Enabled = false
		if err := s.st.SaveRankChart(c); err != nil {
			return disabled, err
		}
		disabled++
	}
	return disabled, nil
}

func (s *Service) SetSourceChartsVisible(sourceID string, keys []string, hidden bool) error {
	return s.st.SetSourceChartsVisible(sourceID, keys, hidden)
}

func (s *Service) Rename(chartID, name string) (bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return false, fmt.Errorf("名称不能为空")
	}
	return s.st.RenameRankChart(chartID, name)
}

// PrepareChart 校验并归一化榜单定义，但不落库。供创建和添加前测试共用。
func (s *Service) PrepareChart(c model.RankChart) (model.RankChart, error) {
	c.Engine = strings.ToLower(strings.TrimSpace(c.Engine))
	c.Provider = strings.ToLower(strings.TrimSpace(c.Provider))
	c.Name = strings.TrimSpace(c.Name)
	c.URLTemplate = strings.TrimSpace(c.URLTemplate)
	if c.Name == "" || c.Provider == "" {
		return c, fmt.Errorf("名称和平台不能为空")
	}
	switch c.Engine {
	case "bilibili":
		if c.URLTemplate == "" {
			c.URLTemplate = bilibiliRankURL
		}
	case "ytdlp":
		if c.URLTemplate == "" {
			return c, fmt.Errorf("自定义 yt-dlp 榜单需要 URL")
		}
	case "rule":
		c.SourceID = strings.TrimSpace(c.SourceID)
		c.ChartKey = strings.TrimSpace(c.ChartKey)
		if c.SourceID == "" || c.ChartKey == "" {
			return c, fmt.Errorf("源榜单需要 sourceId 和 chartKey")
		}
		c.Origin = "source"
		if c.Kind == "" {
			c.Kind = "latest"
		}
	default:
		return c, fmt.Errorf("不支持的榜单引擎: %s", c.Engine)
	}
	if c.ID == "" {
		if c.Engine == "rule" {
			c.ID = "src-" + c.SourceID + "-" + c.ChartKey
		} else {
			c.ID = fmt.Sprintf("probe-%s-%d", c.Provider, time.Now().UnixNano())
		}
	}
	if c.Kind == "" {
		c.Kind = "numeric"
		if c.Engine == "ytdlp" {
			c.Kind = "latest"
		}
	}
	return c, nil
}

// Probe 用临时榜单拉一小批数据，验证配置是否可用；不写快照、不写待入库。
func (s *Service) Probe(ctx context.Context, c model.RankChart, limit int) ([]model.RankEntry, error) {
	c, err := s.PrepareChart(c)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	fetcher := s.fetchers[strings.ToLower(c.Engine)]
	s.mu.RUnlock()
	if fetcher == nil {
		return nil, fmt.Errorf("榜单引擎未注册: %s", c.Engine)
	}
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	entries, err := fetcher.Fetch(ctx, c, Request{Limit: limit, Period: c.Period})
	if err != nil {
		return nil, err
	}
	entries = normalizeEntries(entries, limit)
	if len(entries) == 0 {
		return nil, fmt.Errorf("测试没有返回条目")
	}
	return entries, nil
}

func (s *Service) CreateChart(c model.RankChart) (model.RankChart, error) {
	c, err := s.PrepareChart(c)
	if err != nil {
		return c, err
	}
	// 只有显式传入 ID 时才检查是否已存在；自动生成的 probe-* ID 用于创建。
	if !strings.HasPrefix(c.ID, "probe-") {
		if old, ok, err := s.st.GetRankChart(c.ID); err != nil {
			return c, err
		} else if ok && !old.Hidden {
			return c, fmt.Errorf("榜单已存在: %s", c.ID)
		}
	} else {
		c.ID = fmt.Sprintf("custom-%s-%d", c.Provider, time.Now().UnixNano())
	}
	c.Enabled = true
	if err := s.st.SaveRankChart(c); err != nil {
		return c, err
	}
	return c, nil
}

func (s *Service) Snapshots(chartID string, limit int) ([]model.RankSnapshot, error) {
	return s.st.ListRankSnapshots(chartID, limit)
}

func (s *Service) Diff(chartID string, fromID, toID int64) (Diff, error) {
	if toID == 0 {
		latest, ok, err := s.st.LatestRankSnapshot(chartID)
		if err != nil {
			return Diff{}, err
		}
		if !ok {
			return Diff{}, fmt.Errorf("榜单还没有快照: %s", chartID)
		}
		toID = latest.ID
	}
	to, ok, err := s.st.RankSnapshotByID(toID)
	if err != nil || !ok || to.ChartID != chartID {
		return Diff{}, fmt.Errorf("快照不存在: %d", toID)
	}
	if fromID == 0 {
		prev, ok, err := s.st.RankSnapshotBefore(chartID, toID)
		if err == nil && ok {
			fromID = prev.ID
		}
	}
	var from model.RankSnapshot
	if fromID != 0 {
		from, ok, err = s.st.RankSnapshotByID(fromID)
		if err != nil || !ok || from.ChartID != chartID {
			return Diff{}, fmt.Errorf("快照不存在: %d", fromID)
		}
	}
	fromRank := map[string]int{}
	fromTitle := map[string]string{}
	for _, e := range from.Entries {
		fromRank[e.Token] = e.Rank
		fromTitle[e.Token] = e.Title
	}
	toRank := map[string]int{}
	for _, e := range to.Entries {
		toRank[e.Token] = e.Rank
	}
	out := make([]DiffEntry, 0, len(to.Entries)+len(from.Entries))
	for _, e := range to.Entries {
		d := DiffEntry{Token: e.Token, Title: e.Title, ToRank: e.Rank, Status: "new"}
		if old, ok := fromRank[e.Token]; ok {
			d.FromRank = old
			d.Change = old - e.Rank
			switch {
			case d.Change > 0:
				d.Status = "up"
			case d.Change < 0:
				d.Status = "down"
			default:
				d.Status = "same"
			}
		}
		out = append(out, d)
	}
	for _, e := range from.Entries {
		if _, ok := toRank[e.Token]; !ok {
			out = append(out, DiffEntry{Token: e.Token, Title: fromTitle[e.Token], FromRank: e.Rank, Status: "out"})
		}
	}
	return Diff{ChartID: chartID, From: fromID, To: toID, Entries: out}, nil
}

func normalizeEntries(in []model.RankEntry, limit int) []model.RankEntry {
	return normalizeEntriesFrom(in, limit, 0)
}

// trimIncremental 在遇到连续一批已处理条目后丢弃后面的旧尾部。
// 新条目通常集中在榜单前部；保留完整的末尾只会反复处理已入库内容。
func trimIncremental(in []model.RankEntry, known map[string]bool, stopAfter int) []model.RankEntry {
	if len(known) == 0 || len(in) == 0 {
		return in
	}
	if stopAfter <= 0 {
		stopAfter = 5
	}
	run, sawNew := 0, false
	for i, e := range in {
		if known[e.Token] {
			run++
			if sawNew && run >= stopAfter {
				return in[:i-run+1]
			}
		} else {
			sawNew = true
			run = 0
		}
	}
	return in
}

func normalizeEntriesFrom(in []model.RankEntry, limit, rankBase int) []model.RankEntry {
	seen := map[string]bool{}
	out := make([]model.RankEntry, 0, len(in))
	for _, e := range in {
		e.Token = strings.TrimSpace(e.Token)
		if e.Token == "" {
			continue
		}
		if seen[e.Token] {
			continue
		}
		seen[e.Token] = true
		provider, native, ok := identity.ParseToken(e.Token)
		if !ok {
			continue
		}
		if e.UID == "" {
			e.UID = identity.UID(provider, native)
		}
		e.PageURL = strings.TrimSpace(e.PageURL)
		e.Title = strings.TrimSpace(e.Title)
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rank == 0 || out[j].Rank == 0 {
			return i < j
		}
		return out[i].Rank < out[j].Rank
	})
	for i := range out {
		out[i].Rank = rankBase + i + 1
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func hashEntries(entries []model.RankEntry) string {
	b, _ := json.Marshal(entries)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ChartFromListSource 把已有的 yt-dlp 列表源变成 latest 类型榜单。
func ChartFromListSource(key, name, provider, url string) model.RankChart {
	return model.RankChart{
		ID: "ytdlp-" + key, Name: name, Provider: provider, Engine: "ytdlp",
		Kind: "latest", URLTemplate: url, Enabled: true,
	}
}

func IDString(id int64) string { return strconv.FormatInt(id, 10) }
