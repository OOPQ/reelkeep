package api

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/dedupe"
	"github.com/OOPQ/reelkeep/internal/model"
)

type dedupeEngineInfo struct {
	Path      string `json:"path"`
	Version   string `json:"version"`
	Available bool   `json:"available"`
	Error     string `json:"error"`
}

type dedupeJobState struct {
	Running    bool
	Phase      string
	StartedAt  string
	FinishedAt string
	Error      string
	Warnings   []string
	Cancel     context.CancelFunc
}

type dedupeItem struct {
	Row       model.Row `json:"row"`
	Size      int64     `json:"size"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Duration  float64   `json:"duration"`
	Bitrate   uint64    `json:"bitrate"`
	Codec     string    `json:"codec"`
	FPS       float64   `json:"fps"`
	Suggested bool      `json:"suggested"`
	Protected bool      `json:"protected"`
}

type dedupeGroup struct {
	ID             string       `json:"id"`
	Signature      string       `json:"signature"`
	Kinds          []string     `json:"kinds"`
	Confidence     string       `json:"confidence"`
	Reasons        []string     `json:"reasons"`
	SuggestedToken string       `json:"suggestedToken"`
	Items          []dedupeItem `json:"items"`
}

type dedupeReport struct {
	GeneratedAt   string        `json:"generatedAt"`
	EnginePath    string        `json:"enginePath"`
	EngineVersion string        `json:"engineVersion"`
	Groups        []dedupeGroup `json:"groups"`
	Warnings      []string      `json:"warnings"`
}

type dedupeStats struct {
	Groups int `json:"groups"`
	Items  int `json:"items"`
	Exact  int `json:"exact"`
	High   int `json:"high"`
	Review int `json:"review"`
}

type tokenBucket struct {
	tokens  map[string]bool
	kinds   map[dedupe.Kind]bool
	entries map[string]dedupe.Entry
}

func (s *Server) loadDedupeState() {
	if ignores, err := s.st.LoadDedupeIgnores(); err == nil {
		s.dedupeMu.Lock()
		s.dedupeIgnores = ignores
		s.dedupeMu.Unlock()
	}
	b, err := os.ReadFile(filepath.Join(s.paths.DataDir, "dedupe.json"))
	if err != nil {
		return
	}
	var report dedupeReport
	if json.Unmarshal(b, &report) == nil {
		s.dedupeMu.Lock()
		s.dedupeReport = &report
		if report.EnginePath != "" {
			if st, err := os.Stat(report.EnginePath); err == nil && !st.IsDir() {
				s.dedupeEngine = dedupeEngineInfo{Path: report.EnginePath, Version: report.EngineVersion, Available: true}
			}
		}
		s.dedupeMu.Unlock()
	}
}

func (s *Server) saveDedupeReport(report *dedupeReport) {
	if report == nil {
		return
	}
	b, err := json.Marshal(report)
	if err != nil {
		return
	}
	dir := s.paths.DataDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp := filepath.Join(dir, "dedupe.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, filepath.Join(dir, "dedupe.json"))
}

func normalizeDedupePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.TrimPrefix(path, `\\?\`)
		path = strings.ToLower(path)
	}
	return path
}

func dedupeSignature(tokens []string) string {
	cp := append([]string{}, tokens...)
	sort.Strings(cp)
	sum := sha1.Sum([]byte(strings.Join(cp, "\x1f")))
	return hex.EncodeToString(sum[:])
}

func (s *Server) dedupePhase(phase string) {
	s.dedupeMu.Lock()
	if s.dedupeJob != nil {
		s.dedupeJob.Phase = phase
	}
	s.dedupeMu.Unlock()
}

func (s *Server) runDedupeScan(ctx context.Context, runner dedupe.Runner, rows []model.Row) {
	report, warnings, err := s.buildDedupeReport(ctx, runner, rows)
	s.dedupeMu.Lock()
	defer s.dedupeMu.Unlock()
	job := s.dedupeJob
	if job == nil {
		return
	}
	job.Running = false
	job.FinishedAt = time.Now().Format(time.RFC3339)
	job.Warnings = warnings
	if err != nil {
		if ctx.Err() != nil {
			job.Error = "已取消"
		} else {
			job.Error = err.Error()
		}
		return
	}
	report.Warnings = warnings
	report.EngineVersion = s.dedupeEngine.Version
	s.dedupeReport = report
	s.saveDedupeReport(report)
	job.Phase = "done"
}

func coverCandidates(dir, token, sourceID string) []string {
	var out []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		p := normalizeDedupePath(filepath.Join(dir, name+".jpg"))
		for _, old := range out {
			if old == p {
				return
			}
		}
		out = append(out, p)
	}
	// 新缓存按完整 token 命名；老缓存/外部工具常只保留原生 id。
	add(token)
	if i := strings.LastIndex(token, "@"); i >= 0 {
		add(token[i+1:])
	}
	if sourceID != "" && sourceID != token {
		add(sourceID)
	}
	return out
}

func (s *Server) buildDedupeReport(ctx context.Context, runner dedupe.Runner, rows []model.Row) (*dedupeReport, []string, error) {
	media := make(map[string]*model.Row, len(rows))
	covers := make(map[string]*model.Row, len(rows)*2)
	for i := range rows {
		row := &rows[i]
		if row.Status == "recycled" {
			continue
		}
		if p := normalizeDedupePath(row.FilePath); p != "" {
			media[p] = row
		}
		for _, p := range coverCandidates(s.paths.Covers, row.Token, row.SourceID) {
			if _, exists := covers[p]; !exists {
				covers[p] = row
			}
		}
	}

	var raw []*tokenBucket
	var warnings []string
	scans := []struct {
		kind  dedupe.Kind
		dir   string
		label string
	}{
		{dedupe.KindExact, s.paths.Content, "完全相同文件"},
		{dedupe.KindImage, s.paths.Covers, "相似封面"},
		{dedupe.KindVideo, s.paths.Content, "相似视频"},
	}
	scanned := 0
	for _, sc := range scans {
		if err := ctx.Err(); err != nil {
			return nil, warnings, err
		}
		if st, err := os.Stat(sc.dir); err != nil || !st.IsDir() {
			warnings = append(warnings, sc.label+"：目录不存在")
			continue
		}
		if sc.kind == dedupe.KindVideo && !hasFFprobe(runner.FFmpegDir) {
			warnings = append(warnings, sc.label+"：未找到 ffprobe，需要完整 FFmpeg（ffmpeg + ffprobe），已跳过视频指纹")
			continue
		}
		s.dedupePhase(sc.label)
		groups, err := runner.Scan(ctx, sc.kind, sc.dir)
		if err != nil {
			if ctx.Err() != nil {
				return nil, warnings, ctx.Err()
			}
			warnings = append(warnings, sc.label+"："+err.Error())
			continue
		}
		scanned++
		for _, g := range groups {
			b := &tokenBucket{tokens: map[string]bool{}, kinds: map[dedupe.Kind]bool{}, entries: map[string]dedupe.Entry{}}
			for _, e := range g.Entries {
				var row *model.Row
				if sc.kind == dedupe.KindImage {
					row = covers[normalizeDedupePath(e.Path)]
				} else {
					row = media[normalizeDedupePath(e.Path)]
				}
				if row == nil {
					continue
				}
				b.tokens[row.Token] = true
				b.kinds[sc.kind] = true
				if old, ok := b.entries[row.Token]; !ok || e.Size > old.Size {
					b.entries[row.Token] = e
				}
			}
			if len(b.tokens) >= 2 {
				raw = append(raw, b)
			}
		}
	}
	if scanned == 0 && len(warnings) > 0 {
		return nil, warnings, fmt.Errorf("没有可用的查重扫描：%s", strings.Join(warnings, "；"))
	}

	merged := mergeTokenBuckets(raw)
	rowsByToken := make(map[string]*model.Row, len(rows))
	for i := range rows {
		rowsByToken[rows[i].Token] = &rows[i]
	}
	report := &dedupeReport{
		GeneratedAt:   time.Now().Format(time.RFC3339),
		EnginePath:    runner.Path,
		EngineVersion: "",
		Warnings:      warnings,
	}
	for _, b := range merged {
		g := s.makeDedupeGroup(b, rowsByToken)
		if len(g.Items) >= 2 {
			report.Groups = append(report.Groups, g)
		}
	}
	sort.SliceStable(report.Groups, func(i, j int) bool {
		if report.Groups[i].Confidence != report.Groups[j].Confidence {
			return confidenceRank(report.Groups[i].Confidence) > confidenceRank(report.Groups[j].Confidence)
		}
		return len(report.Groups[i].Items) > len(report.Groups[j].Items)
	})
	return report, warnings, nil
}

func confidenceRank(v string) int {
	switch v {
	case "exact":
		return 3
	case "high":
		return 2
	case "review":
		return 1
	}
	return 0
}

func mergeTokenBuckets(in []*tokenBucket) []*tokenBucket {
	out := make([]*tokenBucket, 0, len(in))
	for _, b := range in {
		out = append(out, b)
	}
	changed := true
	for changed {
		changed = false
		for i := 0; i < len(out) && !changed; i++ {
			for j := i + 1; j < len(out); j++ {
				if len(intersectTokens(out[i].tokens, out[j].tokens)) < 2 {
					continue
				}
				for token := range out[j].tokens {
					out[i].tokens[token] = true
				}
				for token, entry := range out[j].entries {
					if old, ok := out[i].entries[token]; !ok || entry.Size > old.Size {
						out[i].entries[token] = entry
					}
				}
				for kind := range out[j].kinds {
					out[i].kinds[kind] = true
				}
				out = append(out[:j], out[j+1:]...)
				changed = true
				break
			}
		}
	}
	return out
}

func intersectTokens(a, b map[string]bool) map[string]bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	out := map[string]bool{}
	for token := range a {
		if b[token] {
			out[token] = true
		}
	}
	return out
}

func hasFFprobe(dir string) bool {
	if dir != "" {
		for _, name := range []string{"ffprobe.exe", "ffprobe"} {
			if st, err := os.Stat(filepath.Join(dir, name)); err == nil && !st.IsDir() {
				return true
			}
		}
	}
	_, err := exec.LookPath("ffprobe")
	return err == nil
}

func (s *Server) makeDedupeGroup(b *tokenBucket, rows map[string]*model.Row) dedupeGroup {
	tokens := make([]string, 0, len(b.tokens))
	for token := range b.tokens {
		if rows[token] != nil {
			tokens = append(tokens, token)
		}
	}
	sort.Strings(tokens)
	group := dedupeGroup{
		Signature: dedupeSignature(tokens),
		Kinds:     make([]string, 0, len(b.kinds)),
		Items:     make([]dedupeItem, 0, len(tokens)),
	}
	for kind := range b.kinds {
		group.Kinds = append(group.Kinds, string(kind))
	}
	sort.Strings(group.Kinds)
	group.ID = group.Signature[:12]
	group.Reasons = make([]string, 0, len(b.kinds))
	if b.kinds[dedupe.KindExact] {
		group.Reasons = append(group.Reasons, "文件完全相同")
	}
	if b.kinds[dedupe.KindVideo] {
		group.Reasons = append(group.Reasons, "视频内容相似")
		minDur, maxDur := 0.0, 0.0
		for _, token := range tokens {
			e := b.entries[token]
			if e.Duration <= 0 {
				continue
			}
			if minDur == 0 || e.Duration < minDur {
				minDur = e.Duration
			}
			if e.Duration > maxDur {
				maxDur = e.Duration
			}
		}
		if minDur > 0 && maxDur > 0 && minDur/maxDur < 0.8 {
			group.Reasons = append(group.Reasons, "可能片段包含")
		}
	}
	if b.kinds[dedupe.KindImage] {
		group.Reasons = append(group.Reasons, "封面相似")
	}
	switch {
	case b.kinds[dedupe.KindExact]:
		group.Confidence = "exact"
	case b.kinds[dedupe.KindVideo]:
		group.Confidence = "high"
	default:
		group.Confidence = "review"
	}

	bestScore := -1.0
	for _, token := range tokens {
		row := rows[token]
		e := b.entries[token]
		size := e.Size
		if size <= 0 {
			size, _ = strconv.ParseInt(row.FileSize, 10, 64)
		}
		duration := e.Duration
		if duration <= 0 {
			duration, _ = strconv.ParseFloat(row.Seconds, 64)
		}
		width, height := 0, 0
		if e.Width != nil {
			width = *e.Width
		}
		if e.Height != nil {
			height = *e.Height
		}
		rating, _ := strconv.ParseFloat(row.Rating, 64)
		score := float64(width)*float64(height)*1e9 + float64(size) + rating*1e6
		item := dedupeItem{
			Row: *row, Size: size, Width: width, Height: height,
			Duration: duration, Bitrate: e.Bitrate, Codec: e.Codec, FPS: e.FPS,
		}
		if score > bestScore {
			bestScore = score
			group.SuggestedToken = token
		}
		group.Items = append(group.Items, item)
	}
	for i := range group.Items {
		group.Items[i].Suggested = group.Items[i].Row.Token == group.SuggestedToken
	}
	sort.SliceStable(group.Items, func(i, j int) bool {
		return group.Items[i].Suggested && !group.Items[j].Suggested
	})
	return group
}

func dedupeBetter(a, b dedupeItem, policy string) bool {
	area := func(it dedupeItem) int { return it.Width * it.Height }
	timeOf := func(it dedupeItem) string {
		if it.Row.FileAddedAt != "" {
			return it.Row.FileAddedAt
		}
		return it.Row.FirstSeen
	}
	switch policy {
	case "smallest":
		if a.Size != b.Size {
			return a.Size < b.Size
		}
	case "shortest":
		if la, lb := len(a.Row.FilePath), len(b.Row.FilePath); la != lb {
			return la < lb
		}
	case "largest":
		if a.Size != b.Size {
			return a.Size > b.Size
		}
	case "newest":
		if at, bt := timeOf(a), timeOf(b); at != bt {
			return at > bt
		}
	case "oldest":
		if at, bt := timeOf(a), timeOf(b); at != bt {
			return at < bt
		}
	case "rating":
		ar, _ := strconv.ParseFloat(a.Row.Rating, 64)
		br, _ := strconv.ParseFloat(b.Row.Rating, 64)
		if ar != br {
			return ar > br
		}
	default:
		if area(a) != area(b) {
			return area(a) > area(b)
		}
	}
	if a.Size != b.Size {
		return a.Size > b.Size
	}
	ar, _ := strconv.ParseFloat(a.Row.Rating, 64)
	br, _ := strconv.ParseFloat(b.Row.Rating, 64)
	return ar > br
}

func pathUnderDedupeDir(path, dir string) bool {
	p, d := normalizeDedupePath(path), normalizeDedupePath(dir)
	if p == "" || d == "" {
		return false
	}
	rel, err := filepath.Rel(d, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// protectedTokens 返回落在查重保护目录里的 token；删除入口据此做最后一道拦截。
func (s *Server) protectedTokens(tokens []string) []string {
	s.cfgMu.Lock()
	dirs := append([]string(nil), s.settings.DedupeProtectedDirs...)
	s.cfgMu.Unlock()
	if len(dirs) == 0 || len(tokens) == 0 {
		return nil
	}
	want := make(map[string]bool, len(tokens))
	for _, tk := range tokens {
		want[tk] = true
	}
	var out []string
	s.mu.RLock()
	for i := range s.rows {
		row := &s.rows[i]
		if !want[row.Token] || row.FilePath == "" {
			continue
		}
		for _, dir := range dirs {
			if pathUnderDedupeDir(row.FilePath, dir) {
				out = append(out, row.Token)
				break
			}
		}
	}
	s.mu.RUnlock()
	return out
}

func applyDedupePolicy(groups []dedupeGroup, policy string, protectedDirs []string) {
	if policy == "" {
		policy = "resolution"
	}
	for gi := range groups {
		items := groups[gi].Items
		if len(items) == 0 {
			continue
		}
		best := 0
		for i := 1; i < len(items); i++ {
			if dedupeBetter(items[i], items[best], policy) {
				best = i
			}
		}
		groups[gi].SuggestedToken = items[best].Row.Token
		for i := range items {
			items[i].Suggested = i == best
			items[i].Protected = false
			for _, dir := range protectedDirs {
				if pathUnderDedupeDir(items[i].Row.FilePath, dir) {
					items[i].Protected = true
					break
				}
			}
		}
		groups[gi].Items = items
	}
}

func (s *Server) visibleDedupeGroups(groups []dedupeGroup, keepPolicy string, protectedDirs []string, referenceOnly bool) ([]dedupeGroup, dedupeStats) {
	stats := dedupeStats{}
	if len(groups) == 0 {
		return []dedupeGroup{}, stats
	}
	s.mu.RLock()
	rows := make(map[string]bool, len(s.rows))
	for i := range s.rows {
		if s.rows[i].Status != "recycled" {
			rows[s.rows[i].Token] = true
		}
	}
	s.mu.RUnlock()
	s.dedupeMu.Lock()
	ignores := make(map[string]bool, len(s.dedupeIgnores))
	for k, v := range s.dedupeIgnores {
		ignores[k] = v
	}
	s.dedupeMu.Unlock()

	out := make([]dedupeGroup, 0, len(groups))
	for _, g := range groups {
		if ignores[g.Signature] {
			continue
		}
		items := make([]dedupeItem, 0, len(g.Items))
		for _, item := range g.Items {
			if rows[item.Row.Token] {
				items = append(items, item)
			}
		}
		if len(items) < 2 {
			continue
		}
		if referenceOnly {
			hasReference := false
			for _, item := range items {
				for _, dir := range protectedDirs {
					if pathUnderDedupeDir(item.Row.FilePath, dir) {
						hasReference = true
						break
					}
				}
				if hasReference {
					break
				}
			}
			if !hasReference {
				continue
			}
		}
		tokens := make([]string, 0, len(items))
		for _, item := range items {
			tokens = append(tokens, item.Row.Token)
		}
		g.Signature = dedupeSignature(tokens)
		g.ID = g.Signature[:12]
		if ignores[g.Signature] {
			continue
		}
		g.Items = items
		out = append(out, g)
		stats.Groups++
		stats.Items += len(items)
		switch g.Confidence {
		case "exact":
			stats.Exact++
		case "high":
			stats.High++
		default:
			stats.Review++
		}
	}
	applyDedupePolicy(out, keepPolicy, protectedDirs)
	return out, stats
}

func (s *Server) handleDedupeStatus(w http.ResponseWriter, r *http.Request) {
	s.dedupeMu.Lock()
	var jobInfo map[string]any
	if job := s.dedupeJob; job != nil {
		jobInfo = map[string]any{
			"running": job.Running, "phase": job.Phase,
			"startedAt": job.StartedAt, "finishedAt": job.FinishedAt,
			"error": job.Error, "warnings": job.Warnings,
		}
	}
	s.dedupeMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "job": jobInfo})
}

func (s *Server) handleDedupe(w http.ResponseWriter, r *http.Request) {
	s.dedupeMu.Lock()
	engine := s.dedupeEngine
	job := s.dedupeJob
	groups := []dedupeGroup{}
	lastScan := ""
	warnings := []string{}
	if s.dedupeReport != nil {
		groups = append(groups, s.dedupeReport.Groups...)
		lastScan = s.dedupeReport.GeneratedAt
		warnings = append(warnings, s.dedupeReport.Warnings...)
	}
	var jobInfo map[string]any
	if job != nil {
		jobInfo = map[string]any{
			"running": job.Running, "phase": job.Phase,
			"startedAt": job.StartedAt, "finishedAt": job.FinishedAt,
			"error": job.Error, "warnings": job.Warnings,
		}
	}
	s.dedupeMu.Unlock()

	s.cfgMu.Lock()
	keepPolicy := s.settings.DedupeKeepPolicy
	protectedDirs := append([]string(nil), s.settings.DedupeProtectedDirs...)
	referenceOnly := s.settings.DedupeReferenceOnly
	s.cfgMu.Unlock()
	filtered, stats := s.visibleDedupeGroups(groups, keepPolicy, protectedDirs, referenceOnly)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"engine":        engine,
		"job":           jobInfo,
		"lastScan":      lastScan,
		"warnings":      warnings,
		"keepPolicy":    keepPolicy,
		"referenceOnly": referenceOnly,
		"protectedDirs": protectedDirs,
		"groups":        filtered,
		"stats":         stats,
	})
}

func (s *Server) handleDedupeScan(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.Lock()
	cfg := s.settings
	s.cfgMu.Unlock()
	path, version, err := dedupe.Detect(cfg.CzkawkaPath)
	if err != nil {
		s.dedupeMu.Lock()
		s.dedupeEngine = dedupeEngineInfo{Error: err.Error()}
		s.dedupeMu.Unlock()
		bad(w, err.Error())
		return
	}
	ffmpegDir := ""
	if cfg.FFmpegPath != "" {
		ffmpegDir = filepath.Dir(cfg.FFmpegPath)
	}
	threads := runtime.NumCPU()
	if threads > 8 {
		threads = 8
	}
	if threads < 2 {
		threads = 2
	}
	runner := dedupe.Runner{
		Path: path, FFmpegDir: ffmpegDir, Threads: threads,
		WorkDir: filepath.Join(s.paths.DataDir, "dedupe"),
	}
	s.dedupeMu.Lock()
	if s.dedupeJob != nil && s.dedupeJob.Running {
		s.dedupeMu.Unlock()
		conflict(w, errTaskRunning, "已有查重任务在跑")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.dedupeEngine = dedupeEngineInfo{Path: path, Version: version, Available: true}
	s.dedupeJob = &dedupeJobState{
		Running: true, Phase: "准备扫描", StartedAt: time.Now().Format(time.RFC3339), Cancel: cancel,
	}
	s.dedupeMu.Unlock()

	s.mu.RLock()
	rows := append([]model.Row{}, s.rows...)
	s.mu.RUnlock()
	go s.runDedupeScan(ctx, runner, rows)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDedupeCancel(w http.ResponseWriter, r *http.Request) {
	s.dedupeMu.Lock()
	job := s.dedupeJob
	if job == nil || !job.Running || job.Cancel == nil {
		s.dedupeMu.Unlock()
		bad(w, "没有正在运行的查重任务")
		return
	}
	job.Cancel()
	job.Phase = "取消中"
	s.dedupeMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDedupeIgnored(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListDedupeIgnoreRecords()
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleDedupeUnignore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Signature string `json:"signature"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Signature) == "" {
		bad(w, "signature 为空")
		return
	}
	if err := s.st.DeleteDedupeIgnore(body.Signature); err != nil {
		bad(w, err.Error())
		return
	}
	s.dedupeMu.Lock()
	delete(s.dedupeIgnores, body.Signature)
	s.dedupeMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDedupeIgnore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	if len(body.Tokens) < 2 {
		bad(w, "至少需要两条记录")
		return
	}
	sig := dedupeSignature(body.Tokens)
	raw, _ := json.Marshal(body.Tokens)
	if err := s.st.SaveDedupeIgnore(sig, string(raw)); err != nil {
		bad(w, "保存忽略标记失败："+err.Error())
		return
	}
	s.dedupeMu.Lock()
	s.dedupeIgnores[sig] = true
	if s.dedupeReport != nil {
		kept := s.dedupeReport.Groups[:0]
		for _, g := range s.dedupeReport.Groups {
			if g.Signature != sig {
				kept = append(kept, g)
			}
		}
		s.dedupeReport.Groups = kept
		s.saveDedupeReport(s.dedupeReport)
	}
	s.dedupeMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
