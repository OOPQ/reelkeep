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
)

type Request struct {
	Period string
	Pages  int
	Limit  int
	Cursor string
}

type Fetcher interface {
	Fetch(ctx context.Context, chart model.RankChart, req Request) ([]model.RankEntry, error)
}

type ChartInfo struct {
	Chart  model.RankChart     `json:"chart"`
	Latest *model.RankSnapshot `json:"latest,omitempty"`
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
			// 已存在的榜单只更新定义，保留用户启停/删除状态。
			c.Enabled = old.Enabled
			c.Hidden = old.Hidden
		} else if !c.Enabled {
			c.Enabled = true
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
	out := make([]ChartInfo, 0, len(charts))
	for _, c := range charts {
		info := ChartInfo{Chart: c}
		if snap, ok, err := s.st.LatestRankSnapshot(c.ID); err == nil && ok {
			snap.Entries = nil
			info.Latest = &snap
		}
		out = append(out, info)
	}
	return out, nil
}

func (s *Service) Fetch(ctx context.Context, chartID string, req Request) (model.RankSnapshot, bool, error) {
	chart, ok, err := s.st.GetRankChart(chartID)
	if err != nil {
		return model.RankSnapshot{}, false, err
	}
	if !ok || chart.Hidden {
		return model.RankSnapshot{}, false, fmt.Errorf("榜单不存在: %s", chartID)
	}
	if !chart.Enabled {
		return model.RankSnapshot{}, false, fmt.Errorf("榜单已停用: %s", chartID)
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
	if req.Limit <= 0 || req.Limit > 200 {
		req.Limit = 50
	}
	entries, err := fetcher.Fetch(ctx, chart, req)
	if err != nil {
		_, _ = s.st.SaveRankSnapshot(model.RankSnapshot{
			ChartID: chartID, Status: "failed", Error: err.Error(),
		})
		return model.RankSnapshot{}, false, err
	}
	entries = normalizeEntries(entries, req.Limit)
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
	return snap, false, nil
}

func (s *Service) Latest(chartID string) (model.RankSnapshot, bool, error) {
	return s.st.LatestRankSnapshot(chartID)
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
	snap.Entries = page
	return snap, total, true, nil
}

func (s *Service) Entry(chartID, token string) (model.RankEntry, bool, error) {
	snap, ok, err := s.st.LatestRankSnapshot(chartID)
	if err != nil || !ok {
		return model.RankEntry{}, false, err
	}
	return s.st.RankEntryByToken(snap.ID, token)
}

func (s *Service) SetEnabled(chartID string, enabled bool) (model.RankChart, bool, error) {
	c, ok, err := s.st.GetRankChart(chartID)
	if err != nil || !ok || c.Hidden {
		return c, false, err
	}
	c.Enabled = enabled
	return c, true, s.st.SaveRankChart(c)
}

func (s *Service) Delete(chartID string, purge bool) (bool, error) {
	return s.st.DeleteRankChart(chartID, purge)
}

func (s *Service) ClearSnapshots(chartID string) error {
	return s.st.ClearRankSnapshots(chartID)
}

func (s *Service) Rename(chartID, name string) (bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return false, fmt.Errorf("名称不能为空")
	}
	return s.st.RenameRankChart(chartID, name)
}

func (s *Service) CreateChart(c model.RankChart) (model.RankChart, error) {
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
	default:
		return c, fmt.Errorf("不支持的榜单引擎: %s", c.Engine)
	}
	if c.ID == "" {
		c.ID = fmt.Sprintf("custom-%s-%d", c.Provider, time.Now().UnixNano())
	} else if old, ok, err := s.st.GetRankChart(c.ID); err != nil {
		return c, err
	} else if ok && !old.Hidden {
		return c, fmt.Errorf("榜单已存在: %s", c.ID)
	}
	if c.Kind == "" {
		c.Kind = "numeric"
		if c.Engine == "ytdlp" {
			c.Kind = "latest"
		}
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
		out[i].Rank = i + 1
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
