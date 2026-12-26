package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/cover"
	"github.com/OOPQ/reelkeep/internal/download"
	"github.com/OOPQ/reelkeep/internal/medialayout/migrate"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/netproxy"
	platformpkg "github.com/OOPQ/reelkeep/internal/platform"
	rankpkg "github.com/OOPQ/reelkeep/internal/rank"
	"github.com/OOPQ/reelkeep/internal/scan"
	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/store"
	"github.com/OOPQ/reelkeep/internal/ytdlp"
)

// APIVersion 与旧版 /api/state 的 api 字段保持一致：前端靠它识别「后台还是旧进程」。
const APIVersion = 4

// SlowReq 是慢请求记录。
type SlowReq struct {
	T         string `json:"t"`
	Path      string `json:"path"`
	Ms        int64  `json:"ms"`
	RequestID string `json:"requestId,omitempty"`
}

// Metrics 是接口耗时指标（单机场景，内存里够用）。
type Metrics struct {
	mu           sync.Mutex
	total        int64
	sumMs        float64
	maxMs        int64
	maxPath      string
	slow         []SlowReq
	clientErrors []any
	clientWarns  int64
}

func (m *Metrics) record(path string, ms int64, requestID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.total++
	m.sumMs += float64(ms)
	if ms > m.maxMs {
		m.maxMs, m.maxPath = ms, path
	}
	if ms >= 800 {
		m.slow = append([]SlowReq{{T: time.Now().Format("15:04:05"), Path: path, Ms: ms, RequestID: requestID}}, m.slow...)
		if len(m.slow) > 20 {
			m.slow = m.slow[:20]
		}
	}
}

func (m *Metrics) recordClientError(level, msg, url, requestID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if level == "warn" || level == "warning" {
		m.clientWarns++
		return
	}
	m.clientErrors = append([]any{map[string]any{
		"t": time.Now().Format("15:04:05"), "msg": msg, "url": url, "requestId": requestID,
	}}, m.clientErrors...)
	if len(m.clientErrors) > 50 {
		m.clientErrors = m.clientErrors[:50]
	}
}

func (m *Metrics) snapshot(uptimeMin float64) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	avg := 0.0
	if m.total > 0 {
		avg = m.sumMs / float64(m.total)
	}
	slow := m.slow
	if slow == nil {
		slow = []SlowReq{}
	}
	clientErrors := m.clientErrors
	if clientErrors == nil {
		clientErrors = []any{}
	}
	return map[string]any{
		"total":        m.total,
		"avgMs":        avg,
		"maxMs":        m.maxMs,
		"maxPath":      m.maxPath,
		"slow":         slow,
		"clientErrors": clientErrors,
		"clientWarns":  m.clientWarns,
		"uptime":       uptimeMin,
	}
}

// Server 是 HTTP 层的全部状态。
type Server struct {
	paths    config.Paths
	st       *store.Store
	reg      *source.Registry
	srcMgr   SourceManager
	dl       *download.Manager
	rank     *rankpkg.Service
	settings config.Settings
	ytdlp    *ytdlp.Client
	ytMu     sync.Mutex
	tools    *toolState
	version  string
	assets   fs.FS // dist 目录
	started  time.Time

	mu              sync.RWMutex
	rows            []model.Row
	index           scan.Index
	deleted         map[string]model.DeletedToken
	rev             int64
	rowsRev         int64
	coverRev        int64
	previewRev      int64
	coverMissing    int
	previewWake     chan struct{}
	previewCancel   context.CancelFunc
	transcodeMu     sync.Mutex
	transcode       *transcodeJob
	transcodeCancel context.CancelFunc
	chartJobMu      sync.Mutex
	chartJob        *chartJob
	uids            sync.Map // token -> uid，用于封面/缩略图按 uid 命名
	mediaPort       int
	coverPort       int

	// covers 负责封面路径、下载/抽帧、任务队列与状态投影。
	covers *cover.Service
	// layout 负责媒体布局迁移的计划、执行、续跑与回滚。
	layout *migrate.Service

	scanMu sync.Mutex
	// mediaMu 串行化会搬动/删除成品文件的维护操作（布局迁移、压缩、导入、删除）。
	mediaMu  sync.Mutex
	cfgMu    sync.Mutex // 串行化设置保存，避免两次保存互相覆盖
	logbuf   *Log
	metrics  *Metrics
	mediaKey string
	port     int

	jobMu sync.Mutex
	job   *scrapeJob

	dedupeMu      sync.Mutex
	dedupeJob     *dedupeJobState
	dedupeReport  *dedupeReport
	dedupeIgnores map[string]bool
	dedupeEngine  dedupeEngineInfo

	platformMu   sync.Mutex
	platformList []platformpkg.Platform
	platformAt   time.Time

	snapMu   sync.Mutex
	snapJobs map[string]*snapshotJob

	healthMu     sync.Mutex
	healthReport *healthReport
	overviewMu   sync.Mutex
	overviewAt   time.Time
	overview     *storageOverview

	desktop      bool
	win          WindowController
	picker       func() (string, error)
	filePicker   func() (string, error)
	loginWin     func(id, loginURL string) error
	loginCapture func(id string) (string, error)
}

// SetRank 注入榜单服务（启动器创建）。
func (s *Server) SetRank(svc *rankpkg.Service) {
	s.mu.Lock()
	s.rank = svc
	s.mu.Unlock()
}

// SetYtDlp 注入共享的 yt-dlp 客户端（启动器创建，设置页可改路径）。
func (s *Server) SetYtDlp(c *ytdlp.Client) {
	s.mu.Lock()
	s.ytdlp = c
	s.mu.Unlock()
}

func (s *Server) ytClient() *ytdlp.Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ytdlp
}

// SetVersion 记录当前版本（更新检查用）。
func (s *Server) SetVersion(v string) {
	s.mu.Lock()
	s.version = v
	s.mu.Unlock()
}

// New 创建 Server。assets 应为 dist 的 fs.FS。
func New(paths config.Paths, st *store.Store, reg *source.Registry, mgr SourceManager,
	dl *download.Manager, settings config.Settings, assets fs.FS) *Server {
	s := &Server{
		paths:         paths,
		st:            st,
		reg:           reg,
		srcMgr:        mgr,
		dl:            dl,
		settings:      settings,
		assets:        assets,
		started:       time.Now(),
		logbuf:        &Log{},
		metrics:       &Metrics{},
		tools:         newToolState(),
		deleted:       map[string]model.DeletedToken{},
		snapJobs:      map[string]*snapshotJob{},
		dedupeIgnores: map[string]bool{},
		previewWake:   make(chan struct{}, 1),
	}
	s.covers = cover.NewService(cover.Deps{
		CoversDir:   paths.Covers,
		ThumbsDir:   paths.Thumbs,
		DataDir:     paths.DataDir,
		Store:       st,
		Rows:        s.snapshotRows,
		LookupToken: s.rowByToken,
		LookupUID:   s.rowByUID,
		UIDForToken: s.uidForToken,
		FFmpeg:      s.ffmpegPath,
		Proxy: func() netproxy.Config {
			s.mu.RLock()
			defer s.mu.RUnlock()
			return netproxy.NewConfig(s.settings.ProxyMode, s.settings.Proxy)
		},
		OnCoverChanged: s.BumpCover,
		OnBump:         s.Bump,
	})
	s.layout = migrate.New(migrate.Options{
		ContentDir:    paths.Content,
		DataDir:       paths.DataDir,
		Store:         st,
		Rows:          s.snapshotRows,
		HasDownloader: dl != nil,
		Log:           func(area, msg string) { s.logbuf.Add(area, msg) },
		Reload:        s.reloadAfterLayout,
	})
	return s
}

// snapshotRows 返回当前台账行的副本（封面 worker 播种用）。
func (s *Server) snapshotRows() []model.Row {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Row(nil), s.rows...)
}

func (s *Server) uidForToken(token string) string {
	if v, ok := s.uids.Load(token); ok {
		if uid, _ := v.(string); uid != "" {
			return uid
		}
	}
	return ""
}

// SetPort 让媒体地址能拼出正确端口。
func (s *Server) SetPort(p int) { s.port = p }

func (s *Server) SetAssetPorts(mediaPort, coverPort int) {
	s.mediaPort, s.coverPort = mediaPort, coverPort
}

// MediaHandler 只承载视频流，独立端口/源，避免封面慢请求占满连接池。
func (s *Server) MediaHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /media/stream/", s.handleStream)
	mux.HandleFunc("GET /media/", s.handleMedia)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		mux.ServeHTTP(w, r)
	})
}

// CoverHandler 只承载封面图片。
func (s *Server) CoverHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/cover", s.handleCover)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		mux.ServeHTTP(w, r)
	})
}

// Port 返回监听端口。
func (s *Server) Port() int { return s.port }

// Log 暴露日志缓冲区。
func (s *Server) LogBuffer() *Log { return s.logbuf }

// SetLogFile 让结构化日志同时追加到项目日志文件。
func (s *Server) SetLogFile(path string) {
	if s.logbuf != nil {
		s.logbuf.SetFile(path)
	}
}

func randomKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) rebuildUIDs(rows []model.Row) {
	s.uids.Range(func(k, _ any) bool {
		s.uids.Delete(k)
		return true
	})
	for i := range rows {
		if rows[i].Token != "" && rows[i].UID != "" {
			s.uids.Store(rows[i].Token, rows[i].UID)
		}
	}
}

// Boot 加载台账、删除记录，并做一次启动扫盘。
func (s *Server) Boot() error {
	rows, err := s.st.LoadRows()
	if err != nil {
		return fmt.Errorf("读取台账: %w", err)
	}
	s.mu.Lock()
	s.rows = rows
	s.deleted = s.st.LoadDeleted(s.paths.DataDir)
	s.mediaKey = randomKey()
	s.rev++
	s.rowsRev++
	s.mu.Unlock()
	s.rebuildUIDs(rows)

	s.loadDedupeState()

	// 文件布局迁移必须在维护中心显式触发（可预演、可撤销）；启动时只续跑
	// 已开始但未完成的迁移日志，不主动搬动旧布局文件。
	if n := s.resumeMediaLayout(); n > 0 {
		s.logbuf.Add("repair", "continued media layout migration: "+itoa(n))
	}
	if n := s.relinkMediaLocations(); n > 0 {
		s.logbuf.Add("repair", "relinked media files after database restore: "+itoa(n))
	}
	if _, err := s.Scan(false); err != nil {
		return err
	}
	s.logbuf.Add("boot", fmt.Sprintf("已加载 %d 条台账，媒体目录 %s", len(rows), s.paths.Content))
	return nil
}

// Scan 扫盘并回填（manual=true 时由「扫库」按钮触发），返回落库行数。
func (s *Server) Scan(manual bool) (int, error) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()

	idx := scan.Build(s.paths.Content)
	s.mu.Lock()
	rows := s.rows
	dirty, _, _ := idx.Apply(rows, false)
	kept, extra, removed := dedupeScannedRows(rows)
	if len(extra) > 0 {
		dirty = append(dirty, extra...)
	}
	dirty = dedupeDirty(dirty)
	if len(removed) > 0 {
		removedSet := make(map[string]bool, len(removed))
		for _, t := range removed {
			removedSet[strings.ToLower(t)] = true
		}
		filtered := dirty[:0]
		for _, r := range dirty {
			if !removedSet[strings.ToLower(r.Token)] {
				filtered = append(filtered, r)
			}
		}
		dirty = filtered
	}
	s.rows = kept
	s.index = idx
	s.mu.Unlock()

	if len(dirty) > 0 {
		if err := s.st.UpsertRows(dirty); err != nil {
			return 0, err
		}
	}
	if len(removed) > 0 {
		// 合并的是「导入时误建的 local 行」，不写入 deleted_tokens，避免以后无法重新导入。
		if err := s.st.RemovePermanently(removed, nil); err != nil {
			return 0, err
		}
	}
	s.mu.Lock()
	s.rev++
	s.rowsRev++
	s.mu.Unlock()
	s.refreshCoverMissing()
	s.invalidateStorageOverview()
	if manual {
		s.logbuf.Add("scan", fmt.Sprintf("扫描 %s：文件 %d / 台账 %d，变更 %d，合并重复 %d",
			s.paths.Content, len(idx.Files), len(kept), len(dirty), len(removed)))
	}
	return len(dirty) + len(removed), nil
}

func (s *Server) refreshCoverMissing() {
	s.mu.RLock()
	rows := s.rows
	s.mu.RUnlock()
	missing := 0
	for i := range rows {
		r := &rows[i]
		if r.CoverURL == "" && r.FileName == "" {
			continue
		}
		tk := r.Token
		if s.hasCover(tk) {
			continue
		}
		if _, err := os.Stat(s.thumbPath(tk)); err == nil {
			continue
		}
		if _, err := os.Stat(s.legacyThumbPath(tk)); err == nil {
			continue
		}
		if _, err := os.Stat(s.coverPath(tk) + ".missing"); err == nil {
			continue
		}
		if _, err := os.Stat(s.legacyCoverPath(tk) + ".missing"); err == nil {
			continue
		}
		missing++
	}
	s.mu.Lock()
	s.coverMissing = missing
	s.mu.Unlock()
}

// ---------- 统计 / 派生数据 ----------

// ResCount 是分辨率分布。
type ResCount struct {
	Res   string `json:"res"`
	Count int    `json:"count"`
}

// Stats 与旧版 /api/state.stats 字段一一对应。
type Stats struct {
	Total        int          `json:"total"`
	New          int          `json:"new"`
	Done         int          `json:"done"`
	Recycled     int          `json:"recycled"`
	Failed       int          `json:"failed"`
	Hours        float64      `json:"hours"`
	TodayAdded   int          `json:"todayAdded"`
	TodayHours   float64      `json:"todayHours"`
	ByRes        []ResCount   `json:"byRes"`
	LedgerPath   string       `json:"ledgerPath"`
	LastSeen     string       `json:"lastSeen"`
	Busy         bool         `json:"busy"`
	Downloaded   int          `json:"downloaded"`
	Missing      int          `json:"missing"`
	Favorites    int          `json:"favorites"`
	CoverMissing int          `json:"coverMissing"`
	Watched      int          `json:"watched"`
	ToWatch      int          `json:"toWatch"`
	DiskGB       float64      `json:"diskGB"`
	ContentDir   string       `json:"contentDir"`
	DirExists    bool         `json:"dirExists"`
	FileCount    int          `json:"fileCount"`
	PartialCount int          `json:"partialCount"`
	DirGB        float64      `json:"dirGB"`
	Orphans      []scan.Entry `json:"orphans"`
	OrphanCount  int          `json:"orphanCount"`
	LastScan     string       `json:"lastScan"`
}

func statsFrom(rows []model.Row, idx scan.Index, coverMissing int, ledgerPath, contentDir string) Stats {
	st := Stats{LedgerPath: ledgerPath, ContentDir: contentDir, DirExists: idx.Exists}
	counts := map[string]int{}
	resCount := map[string]int{}
	var secs int64
	var todaySecs int64
	var bytesSum float64
	today := time.Now().Format("2006-01-02")
	var lastSeen string
	for i := range rows {
		r := &rows[i]
		if _, ok := counts[r.Status]; !ok {
			counts[r.Status] = 0
		}
		counts[r.Status]++
		if r.Status == "recycled" {
			// 回收站条目不计入时长/磁盘/未下载等统计，避免和「总数」口径不一致。
			continue
		}
		if v, err := strconv.ParseInt(r.Seconds, 10, 64); err == nil && v > 0 {
			secs += v
			if strings.HasPrefix(r.FirstSeen, today) {
				todaySecs += v
			}
		}
		if v, err := strconv.ParseFloat(r.FileSize, 64); err == nil && v > 0 {
			bytesSum += v
		}
		if r.FileName != "" {
			st.Downloaded++
			if r.LastPlay == "" {
				st.ToWatch++
			}
		}
		if r.LastPlay != "" {
			st.Watched++
		}
		if r.Fav == "1" {
			st.Favorites++
		}
		if strings.HasPrefix(r.FirstSeen, today) {
			st.TodayAdded++
		}
		if r.Res != "" {
			resCount[r.Res]++
		}
		if r.LastSeen > lastSeen {
			lastSeen = r.LastSeen
		}
	}
	st.Total = len(rows) - counts["recycled"]
	st.New = counts["new"]
	st.Done = counts["done"]
	st.Recycled = counts["recycled"]
	st.Failed = counts["failed"]
	st.Hours = round2(float64(secs) / 3600)
	st.TodayHours = round2(float64(todaySecs) / 3600)
	st.Missing = st.Total - st.Downloaded
	st.CoverMissing = coverMissing
	st.DiskGB = round2(bytesSum / (1 << 30))
	st.LastSeen = lastSeen
	st.FileCount = len(idx.Files)
	st.PartialCount = len(idx.Partial)
	for _, f := range idx.Files {
		st.DirGB += float64(f.Size)
	}
	st.DirGB = round2(st.DirGB / (1 << 30))
	for res, n := range resCount {
		st.ByRes = append(st.ByRes, ResCount{Res: res, Count: n})
	}
	sort.Slice(st.ByRes, func(i, j int) bool {
		if st.ByRes[i].Count != st.ByRes[j].Count {
			return st.ByRes[i].Count > st.ByRes[j].Count
		}
		return st.ByRes[i].Res < st.ByRes[j].Res
	})
	if len(st.ByRes) > 6 {
		st.ByRes = st.ByRes[:6]
	}
	if st.ByRes == nil {
		st.ByRes = []ResCount{}
	}
	orphans := scan.OrphansFromIndex(idx, rows)
	st.OrphanCount = len(orphans)
	if len(orphans) > 30 {
		orphans = orphans[:30]
	}
	if orphans == nil {
		orphans = []scan.Entry{}
	}
	st.Orphans = orphans
	st.LastScan = time.Now().Format("2006-01-02 15:04:05")
	return st
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

// countCovers 只扫封面目录（O(文件数)），避免 /api/state 轮询时逐行 stat。
func countCovers(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if !strings.HasSuffix(name, ".jpg") {
			continue
		}
		if st, err := e.Info(); err == nil && st.Size() > 1024 {
			n++
		}
	}
	return n
}

// Project 是 /api/state 和 /api/project 的项目快照。
type Project struct {
	Root       string  `json:"root"`
	Data       string  `json:"data"`
	Media      string  `json:"media"`
	Covers     string  `json:"covers"`
	Exists     bool    `json:"exists"`
	VideoCount int     `json:"videoCount"`
	VideoGB    float64 `json:"videoGB"`
	CoverCount int     `json:"coverCount"`
	DiskGB     float64 `json:"diskGB"`
	Ledger     string  `json:"ledger"`
	Database   string  `json:"database"`
}

func (s *Server) project() Project {
	s.mu.RLock()
	idx := s.index
	rows := append([]model.Row(nil), s.rows...)
	s.mu.RUnlock()
	var gb float64
	for _, f := range idx.Files {
		gb += float64(f.Size)
	}
	videoCount := len(idx.Files)
	var rowBytes float64
	rowVideos := 0
	coverCount := 0
	for i := range rows {
		if rows[i].CoverURL != "" {
			coverCount++
		} else if rows[i].Token != "" {
			if st, err := os.Stat(s.coverPath(rows[i].Token)); err == nil && st.Size() > 1024 {
				coverCount++
			}
		}
		if rows[i].FileName == "" {
			continue
		}
		rowVideos++
		if v, err := strconv.ParseFloat(rows[i].FileSize, 64); err == nil && v > 0 {
			rowBytes += v
		}
	}
	if coverCount == 0 {
		coverCount = countCovers(s.paths.Covers)
	}
	if rowVideos > videoCount {
		videoCount = rowVideos
	}
	if rowBytes > gb {
		gb = rowBytes
	}
	return Project{
		Root:       s.paths.Root,
		Data:       s.paths.DataDir,
		Media:      s.paths.Content,
		Covers:     s.paths.Covers,
		Exists:     idx.Exists,
		VideoCount: videoCount,
		VideoGB:    round2(gb / (1 << 30)),
		CoverCount: coverCount,
		DiskGB:     round2(gb / (1 << 30)),
		Ledger:     s.paths.LedgerCSV,
		Database:   s.paths.Database,
	}
}

// attachTags 给返回给前端的 row 补标签，不写入 items 表。
func (s *Server) attachTags(rows []model.Row) []model.Row {
	if len(rows) == 0 {
		return rows
	}
	tokens := make([]string, 0, len(rows))
	for i := range rows {
		tokens = append(tokens, rows[i].Token)
	}
	tags, err := s.st.TagsByToken(tokens)
	if err != nil {
		return rows
	}
	for i := range rows {
		rows[i].Tags = tags[rows[i].Token]
	}
	return rows
}

// SettingsPayload 是前端 settings 的形状。
func (s *Server) settingsPayload() map[string]any {
	s.mu.RLock()
	cfg := s.settings
	s.mu.RUnlock()
	return map[string]any{
		"proxy":               cfg.Proxy,
		"proxyMode":           cfg.ProxyMode,
		"concurrent":          cfg.Concurrent,
		"ffmpegPath":          cfg.FFmpegPath,
		"retryCount":          cfg.RetryCount,
		"retryDelay":          cfg.RetryDelay,
		"httpLimitKB":         cfg.HTTPLimitKB,
		"httpConnections":     cfg.HTTPConnections,
		"perSourceConcurrent": cfg.PerSourceConcurrent,
		"playerVolume":        cfg.PlayerVolume,
		"playerMuted":         cfg.PlayerMuted,
		"playerPlayMode":      cfg.PlayerPlayMode,
		"czkawkaPath":         cfg.CzkawkaPath,
		"dedupeKeepPolicy":    cfg.DedupeKeepPolicy,
		"dedupeProtectedDirs": cfg.DedupeProtectedDirs,
		"dedupeReferenceOnly": cfg.DedupeReferenceOnly,
	}
}

// ---------- 路由 ----------

// Handler 返回完整的 HTTP 处理器。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// 只读
	mux.HandleFunc("GET /api/platforms", s.handlePlatforms)
	mux.HandleFunc("POST /api/platforms/{id}/install", s.handlePlatformInstall)
	mux.HandleFunc("DELETE /api/platforms/{id}", s.handlePlatformUninstall)
	mux.HandleFunc("GET /api/charts", s.handleCharts)
	mux.HandleFunc("GET /api/chart-catalog", s.handleChartCatalog)
	mux.HandleFunc("GET /api/chart-catalog/discover", s.handleChartDiscover)
	mux.HandleFunc("POST /api/charts", s.handleChartCreate)
	mux.HandleFunc("POST /api/charts/test", s.handleChartTest)
	mux.HandleFunc("POST /api/charts/{id}/fetch", s.handleChartFetch)
	mux.HandleFunc("POST /api/charts/{id}/stage", s.handleChartImport)
	mux.HandleFunc("POST /api/charts/{id}/import", s.handleChartImport)
	mux.HandleFunc("POST /api/charts/{id}/ingest", s.handleChartIngest)
	mux.HandleFunc("POST /api/charts/{id}/ignore", s.handleChartIgnore)
	mux.HandleFunc("POST /api/charts/{id}/favorite", s.handleChartFavorite)
	mux.HandleFunc("POST /api/charts/{id}/auto", s.handleChartAuto)
	mux.HandleFunc("POST /api/charts/{id}/rename", s.handleChartRename)
	mux.HandleFunc("POST /api/charts/{id}/restore", s.handleChartRestore)
	mux.HandleFunc("POST /api/charts/{id}/clear", s.handleChartClear)
	mux.HandleFunc("DELETE /api/charts/{id}", s.handleChartDelete)
	mux.HandleFunc("POST /api/charts/{id}/inbox", s.handleChartInbox)
	mux.HandleFunc("GET /api/charts/{id}/inbox-status", s.handleChartInboxStatus)
	mux.HandleFunc("GET /api/charts/{id}/latest", s.handleChartLatest)
	mux.HandleFunc("GET /api/charts/{id}/snapshots", s.handleChartSnapshots)
	mux.HandleFunc("GET /api/charts/{id}/diff", s.handleChartDiff)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/tasks", s.handleTasks)
	mux.HandleFunc("GET /api/tasks/events", s.handleTaskEvents)
	mux.HandleFunc("GET /api/rows", s.handleRows)
	mux.HandleFunc("GET /api/rows/tokens", s.handleRowTokens)
	mux.HandleFunc("GET /api/invalid-files", s.handleInvalidFiles)
	mux.HandleFunc("POST /api/history/clear", s.handleHistoryClear)
	mux.HandleFunc("POST /api/cache/clear", s.handleCacheClear)
	mux.HandleFunc("GET /api/update", s.handleUpdate)
	mux.HandleFunc("POST /api/update/apply", s.handleUpdateApply)
	mux.HandleFunc("GET /api/update/status", s.handleUpdateStatus)
	mux.HandleFunc("POST /api/update/rollback", s.handleUpdateRollback)
	mux.HandleFunc("GET /api/desktop", s.handleDesktop)
	mux.HandleFunc("POST /api/desktop/window", s.handleDesktopWindow)
	mux.HandleFunc("POST /api/desktop/pick-folder", s.handlePickFolder)
	mux.HandleFunc("POST /api/desktop/pick-file", s.handlePickFile)
	mux.HandleFunc("POST /api/desktop/login", s.handleDesktopLogin)
	mux.HandleFunc("POST /api/desktop/login/capture", s.handleDesktopLoginCapture)
	mux.HandleFunc("GET /api/projects", s.handleProjects)
	mux.HandleFunc("POST /api/projects/open", s.handleProjectsOpen)
	mux.HandleFunc("GET /api/project", s.handleProject)
	mux.HandleFunc("GET /api/export", s.handleExport)
	mux.HandleFunc("GET /api/cover", s.handleCover)
	mux.HandleFunc("GET /api/preview", s.handlePreview)
	mux.HandleFunc("POST /api/preview/ensure", s.handlePreviewEnsure)
	mux.HandleFunc("GET /api/preview/status", s.handlePreviewStatus)
	mux.HandleFunc("GET /api/maintenance/transcode/presets", s.handleTranscodePresets)
	mux.HandleFunc("GET /api/maintenance/transcode/status", s.handleTranscodeStatus)
	mux.HandleFunc("GET /api/maintenance/transcode/jobs", s.handleTranscodeJobs)
	mux.HandleFunc("GET /api/maintenance/transcode/candidates", s.handleTranscodeCandidates)
	mux.HandleFunc("GET /api/maintenance/transcode/candidates/{token}", s.handleTranscodeCandidateDetail)
	mux.HandleFunc("GET /api/maintenance/transcode/estimate", s.handleTranscodeEstimate)
	mux.HandleFunc("POST /api/maintenance/transcode/estimate", s.handleTranscodeEstimateBatch)
	mux.HandleFunc("POST /api/maintenance/transcode/jobs/{id}/restore", s.handleTranscodeRestore)
	mux.HandleFunc("POST /api/maintenance/transcode/jobs/{id}/purge", s.handleTranscodePurge)
	mux.HandleFunc("POST /api/maintenance/transcode/cleanup", s.handleTranscodeCleanup)
	mux.HandleFunc("POST /api/maintenance/transcode", s.handleTranscodeStart)
	mux.HandleFunc("POST /api/maintenance/transcode/cancel", s.handleTranscodeCancel)
	mux.HandleFunc("GET /api/logo", s.handleLogo)
	mux.HandleFunc("GET /api/deleted", s.handleDeleted)
	mux.HandleFunc("GET /api/collections", s.handleCollections)
	mux.HandleFunc("GET /api/tags", s.handleTags)
	mux.HandleFunc("GET /api/tags/items", s.handleTagItems)
	mux.HandleFunc("POST /api/tags", s.handleTagsWrite)
	mux.HandleFunc("GET /api/collections/items", s.handleCollectionItems)
	mux.HandleFunc("GET /api/snapshots", s.handleSnapshots)
	mux.HandleFunc("GET /api/snapshot/jobs", s.handleSnapshotJobs)
	mux.HandleFunc("GET /api/snapshot/image", s.handleSnapshotImage)
	mux.HandleFunc("POST /api/snapshot", s.handleSnapshotCreate)
	mux.HandleFunc("POST /api/snapshot/delete", s.handleSnapshotDelete)
	mux.HandleFunc("POST /api/snapshot/cover", s.handleSnapshotCover)
	mux.HandleFunc("POST /api/play", s.handlePlay)
	mux.HandleFunc("POST /api/reveal", s.handleReveal)
	mux.HandleFunc("POST /api/covers/repair", s.handleCoversRepair)
	mux.HandleFunc("POST /api/import/local", s.handleImportLocal)
	mux.HandleFunc("POST /api/project/import", s.handleProjectImport)
	mux.HandleFunc("POST /api/project/open", s.handleProjectOpen)
	mux.HandleFunc("GET /api/download", s.handleDownloadInfo)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("GET /api/diagnostics/scrape", s.handleScrapeDiagnostics)
	mux.HandleFunc("GET /api/diagnostics/scrape/file", s.handleDiagnosticsFile)

	// 写操作
	mux.HandleFunc("POST /api/fav", s.handleFav)
	mux.HandleFunc("POST /api/rate", s.handleRate)
	mux.HandleFunc("POST /api/mark", s.handleMark)
	mux.HandleFunc("POST /api/watched", s.handleWatched)
	mux.HandleFunc("POST /api/restore", s.handleRestore)
	mux.HandleFunc("POST /api/delete", s.handleDelete)
	mux.HandleFunc("POST /api/scan", s.handleScan)
	mux.HandleFunc("POST /api/config", s.handleConfig)
	mux.HandleFunc("GET /api/dedupe", s.handleDedupe)
	mux.HandleFunc("GET /api/dedupe/status", s.handleDedupeStatus)
	mux.HandleFunc("POST /api/dedupe/scan", s.handleDedupeScan)
	mux.HandleFunc("POST /api/dedupe/cancel", s.handleDedupeCancel)
	mux.HandleFunc("POST /api/dedupe/ignore", s.handleDedupeIgnore)
	mux.HandleFunc("GET /api/dedupe/ignored", s.handleDedupeIgnored)
	mux.HandleFunc("POST /api/dedupe/unignore", s.handleDedupeUnignore)
	mux.HandleFunc("POST /api/ffmpeg/install", s.handleFFmpegInstall)
	mux.HandleFunc("GET /api/ytdlp", s.handleYtDlpStatus)
	mux.HandleFunc("POST /api/ytdlp/install", s.handleYtDlpInstall)
	mux.HandleFunc("GET /api/tools/status", s.handleToolsStatus)
	mux.HandleFunc("POST /api/tools/install", s.handleToolsInstall)
	mux.HandleFunc("POST /api/tools/cancel", s.handleToolsCancel)
	mux.HandleFunc("POST /api/tools/select", s.handleToolPick)
	mux.HandleFunc("POST /api/collections", s.handleCollectionsWrite)
	mux.HandleFunc("POST /api/log", s.handleClientLog)

	// 内置解析器与抓取
	mux.HandleFunc("GET /api/sources", s.handleSources)
	mux.HandleFunc("GET /api/list-sources", s.handleListSources)
	mux.HandleFunc("GET /api/providers", s.handleProviders)
	mux.HandleFunc("GET /api/sources/stats", s.handleSourceStats)
	mux.HandleFunc("POST /api/sources/enable", s.handleSourceEnable)
	mux.HandleFunc("POST /api/sources/test", s.handleSourceTest)
	mux.HandleFunc("POST /api/sources/test-all", s.handleSourceTestAll)
	mux.HandleFunc("POST /api/sources/health", s.handleSourceHealth)
	mux.HandleFunc("GET /api/sources/auth", s.handleSourceAuth)
	mux.HandleFunc("POST /api/sources/auth", s.handleSourceAuthSave)
	mux.HandleFunc("POST /api/sources/auth/clear", s.handleSourceAuthClear)
	mux.HandleFunc("POST /api/sources/auth/test", s.handleSourceAuthTest)
	mux.HandleFunc("POST /api/scrape", s.handleScrape)
	mux.HandleFunc("GET /api/inbox", s.handleInbox)
	mux.HandleFunc("GET /api/inbox/summary", s.handleInboxSummary)
	mux.HandleFunc("GET /api/inbox/chart-counts", s.handleInboxChartCounts)
	mux.HandleFunc("POST /api/inbox/apply", s.handleInboxApply)
	mux.HandleFunc("POST /api/inbox/status", s.handleInboxStatus)
	mux.HandleFunc("DELETE /api/inbox/items", s.handleInboxDelete)
	mux.HandleFunc("POST /api/linkgrabber/preview", s.handleLinkPreview)
	mux.HandleFunc("GET /api/linkgrabber", s.handleLinkCandidates)
	mux.HandleFunc("POST /api/linkgrabber/status", s.handleLinkCandidateStatus)
	mux.HandleFunc("DELETE /api/linkgrabber/items", s.handleLinkCandidateDelete)
	mux.HandleFunc("POST /api/job/cancel", s.handleJobCancel)

	// 下载队列
	mux.HandleFunc("POST /api/download", s.handleDownloadAdd)
	mux.HandleFunc("POST /api/download/pause", s.handleDownloadPause)
	mux.HandleFunc("POST /api/download/cancel", s.handleDownloadCancel)
	mux.HandleFunc("POST /api/download/clear-done", s.handleDownloadClearDone)
	mux.HandleFunc("POST /api/download/clear-failed", s.handleDownloadClearFailed)
	mux.HandleFunc("POST /api/download/reset", s.handleDownloadReset)
	mux.HandleFunc("POST /api/download/repair", s.handleDownloadRepair)
	mux.HandleFunc("POST /api/torrent/files", s.handleTorrentFiles)
	mux.HandleFunc("POST /api/torrent/add", s.handleTorrentAdd)
	mux.HandleFunc("GET /api/torrent/jobs", s.handleTorrentJobs)

	// 尚未迁移到 Go 的能力：明确报错，不伪装成功
	mux.HandleFunc("POST /api/refresh-url", s.handleRefreshURL)
	mux.HandleFunc("POST /api/import", s.handleNotYet("链接抓取请使用 /api/scrape 的 url 参数"))
	mux.HandleFunc("POST /api/content/open", s.handleRevealContent)

	// 静态资源与媒体
	mux.HandleFunc("GET /assets/", s.handleAssets)
	mux.HandleFunc("GET /media/", s.handleMedia)

	// 健康检查（比 /api/state 轻，探活与监控用）
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/health/scan", s.handleHealthScan)
	mux.HandleFunc("POST /api/health/refresh", s.handleHealthRefresh)
	mux.HandleFunc("GET /api/maintenance/audit", s.handleMaintenanceAudit)
	mux.HandleFunc("GET /api/maintenance/overview", s.handleMaintenanceOverview)
	mux.HandleFunc("POST /api/maintenance/probe-media", s.handleMaintenanceProbeMedia)
	mux.HandleFunc("GET /api/maintenance/layout", s.handleMediaLayoutStatus)
	mux.HandleFunc("POST /api/maintenance/layout/preview", s.handleMediaLayoutPreview)
	mux.HandleFunc("POST /api/maintenance/layout/apply", s.handleMediaLayoutApply)
	mux.HandleFunc("POST /api/maintenance/layout/rollback", s.handleMediaLayoutRollback)
	mux.HandleFunc("GET /api/logs", s.handleLogs)
	mux.HandleFunc("GET /api/diagnostics", s.handleDiagnostics)
	mux.HandleFunc("GET /api/diagnostics/export", s.handleDiagnosticsExport)
	mux.HandleFunc("GET /api/backups", s.handleBackupList)
	mux.HandleFunc("POST /api/backup", s.handleBackupCreate)
	mux.HandleFunc("POST /api/backup/restore", s.handleBackupRestore)
	mux.HandleFunc("DELETE /api/backup/restore", s.handleBackupCancel)
	mux.HandleFunc("POST /api/app/quit", s.handleAppQuit)
	mux.HandleFunc("GET /api/ui-prefs", s.handleUIPrefsGet)
	mux.HandleFunc("POST /api/ui-prefs", s.handleUIPrefsSet)
	mux.HandleFunc("GET /", s.handleSPA)

	return s.withRequestID(s.withGuard(s.withMetrics(mux)))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	root := s.paths.Root
	ver := s.version
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "version": ver, "project": root, "schemaVersion": store.CurrentSchemaVersion(),
	})
}

func (s *Server) withMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			requestID := w.Header().Get("X-Request-Id")
			if rec := recover(); rec != nil {
				s.logbuf.AddEntry(LogEntry{
					Level: "error", Kind: "panic", RequestID: requestID,
					Message: fmt.Sprintf("%s %s panic: %v", r.Method, r.URL.Path, rec),
					Fields:  map[string]any{"method": r.Method, "path": r.URL.Path},
				})
				internalError(w, "internal")
			}
			ms := time.Since(start).Milliseconds()
			s.metrics.record(r.Method+" "+r.URL.Path, ms, requestID)
			if ms >= 800 {
				s.logbuf.AddEntry(LogEntry{
					Level: "warn", Kind: "slow", RequestID: requestID,
					Message: fmt.Sprintf("慢请求 %s %s %dms", r.Method, r.URL.Path, ms),
					Fields:  map[string]any{"method": r.Method, "path": r.URL.Path, "ms": ms},
				})
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// ---------- 通用响应 ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleNotYet(msg string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bad(w, msg)
	}
}

// Bump 在写操作后推进版本号。
func (s *Server) Bump(rowsChanged bool) {
	s.mu.Lock()
	s.rev++
	if rowsChanged {
		s.rowsRev++
	}
	s.mu.Unlock()
}

// BumpCover invalidates browser cover URLs without forcing a full row refresh.
func (s *Server) BumpCover() {
	s.mu.Lock()
	s.coverRev++
	s.mu.Unlock()
	s.invalidateStorageOverview()
}

func (s *Server) BumpPreview() {
	s.mu.Lock()
	s.previewRev++
	s.mu.Unlock()
	s.invalidateStorageOverview()
}
