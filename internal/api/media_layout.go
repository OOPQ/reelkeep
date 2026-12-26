package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/download"
	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
)

// 媒体布局迁移：把 data.db 指向的旧布局视频（media/<source>/x.mp4、
// media/<engine>/<source>/<uid>.mp4）移动为扁平 media/<source>@<展示名>.mp4。
//
// 这是唯一会批量搬动成品视频的入口：可预演、先备份数据库、逐项写日志、
// 中断后可在启动/再次执行时续跑，也可撤销尚未被后续操作改动的项。
// 未登记的文件、导出、缓存、压缩备份、隔离区与回收站内容不参与迁移。

const mediaLayoutJournalName = "media-layout.json"

type mediaLayoutItem struct {
	Token   string `json:"token"`
	UID     string `json:"uid,omitempty"`
	Source  string `json:"source,omitempty"`
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	Size    int64  `json:"size"`
	Mtime   string `json:"mtime"`
	State   string `json:"state"` // pending | moved | committed | skipped | rolled_back | conflict | failed
	Error   string `json:"error,omitempty"`
}

type mediaLayoutPart struct {
	Token   string `json:"token,omitempty"`
	UID     string `json:"uid,omitempty"`
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
}

type mediaLayoutJournal struct {
	Version    int               `json:"version"`
	ID         string            `json:"id"`
	State      string            `json:"state"` // running | completed | failed | rolled_back
	StartedAt  string            `json:"startedAt"`
	FinishedAt string            `json:"finishedAt,omitempty"`
	Backup     string            `json:"backup,omitempty"`
	Items      []mediaLayoutItem `json:"items"`
	Parts      []mediaLayoutPart `json:"parts,omitempty"`
}

type mediaLayoutChange struct {
	Token   string `json:"token"`
	Title   string `json:"title,omitempty"`
	Source  string `json:"source,omitempty"`
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	Action  string `json:"action"` // move | already | missing | renamed | conflict | task
	Reason  string `json:"reason,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Mtime   string `json:"mtime,omitempty"`
}

type mediaLayoutPlan struct {
	GeneratedAt string              `json:"generatedAt"`
	Total       int                 `json:"total"`
	AlreadyFlat int                 `json:"alreadyFlat"`
	ToMove      int                 `json:"toMove"`
	Renamed     int                 `json:"renamed"`
	Missing     int                 `json:"missing"`
	PartFiles   int                 `json:"partFiles"`
	Items       []mediaLayoutChange `json:"items"`
	Parts       []mediaLayoutChange `json:"partItems"`
}

type mediaLayoutReport struct {
	Plan            mediaLayoutPlan     `json:"plan"`
	Blocked         bool                `json:"blocked"`
	BlockReason     string              `json:"blockReason,omitempty"`
	Migration       *mediaLayoutJournal `json:"migration,omitempty"`
	MigrationActive bool                `json:"migrationActive"`
}

func (s *Server) mediaLayoutJournalPath() string {
	return filepath.Join(s.paths.DataDir, mediaLayoutJournalName)
}

func (s *Server) loadMediaLayoutJournal() (*mediaLayoutJournal, error) {
	b, err := os.ReadFile(s.mediaLayoutJournalPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var j mediaLayoutJournal
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, fmt.Errorf("读取布局迁移日志失败: %w", err)
	}
	return &j, nil
}

func (s *Server) saveMediaLayoutJournal(j *mediaLayoutJournal) error {
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	p := s.mediaLayoutJournalPath()
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// layoutBlockReason 返回当前不能开始/继续/撤销布局迁移的原因。
func (s *Server) layoutBlockReason() string {
	if s.dl != nil {
		info := s.dl.Info()
		if info.Running || (!info.Paused && info.Queued > 0) {
			return "有正在运行或排队的下载任务，请先在下载队列暂停或取消后再迁移文件"
		}
	}
	s.transcodeMu.Lock()
	tj := s.transcode
	running := tj != nil && tj.Running
	s.transcodeMu.Unlock()
	if running {
		return "有正在进行的压缩任务，请等待完成或取消后再迁移文件"
	}
	if jobs, err := s.st.NonTerminalMediaJobs(); err == nil && len(jobs) > 0 {
		return "有未结束的压缩任务记录，请先完成、取消或还原后再迁移文件"
	}
	return ""
}

func pathUnderRoot(root, p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func normPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return strings.ToLower(filepath.Clean(p))
}

// oldDownloadPaths 复刻升级前的下载落点，只用于找出可续传的旧 .part 工作文件。
func oldDownloadPaths(content string, t model.DownloadTask) (final, part string) {
	return download.LegacyPaths(content, t)
}

func taskUIDOf(t model.DownloadTask) string {
	if strings.TrimSpace(t.UID) != "" {
		return strings.TrimSpace(t.UID)
	}
	return model.MediaUID(t.Source, t.SourceID, t.Token)
}

// buildMediaLayoutPlan 按当前台账、索引和下载任务计算布局计划（不写任何东西）。
func (s *Server) buildMediaLayoutPlan() mediaLayoutPlan {
	s.mu.RLock()
	rows := append([]model.Row(nil), s.rows...)
	s.mu.RUnlock()

	plan := mediaLayoutPlan{GeneratedAt: time.Now().Format("2006-01-02 15:04:05"), Items: []mediaLayoutChange{}, Parts: []mediaLayoutChange{}}
	used := map[string]bool{}
	owner := map[string]string{}
	for i := range rows {
		if p := iifPath(rows[i].FilePath); p != "" {
			owner[normPath(p)] = rows[i].Token
		}
	}
	// 先处理已经符合新规则的行，避免旧行抢占它们的名字。
	order := make([]int, 0, len(rows))
	for i := range rows {
		if p := iifPath(rows[i].FilePath); p != "" {
			base := filepath.Base(p)
			if strings.EqualFold(base, medialayout.FileName(rows[i].Source, base)) && filepath.Dir(filepath.Clean(p)) == filepath.Clean(s.paths.Content) {
				order = append(order, i)
				continue
			}
		}
	}
	for i := range rows {
		ok := false
		for _, k := range order {
			if k == i {
				ok = true
				break
			}
		}
		if !ok {
			order = append(order, i)
		}
	}

	for _, i := range order {
		row := &rows[i]
		plan.Total++
		oldPath := strings.TrimSpace(row.FilePath)
		if oldPath == "" {
			if base := strings.TrimSpace(row.FileName); base != "" && !strings.ContainsAny(base, `/\`) {
				if cand := filepath.Join(s.paths.Content, base); fileExists(cand) {
					oldPath = cand
				} else if cand := filepath.Join(s.paths.Content, medialayout.Source(row.Source), base); fileExists(cand) {
					oldPath = cand
				}
			}
		}
		if oldPath == "" || !pathUnderRoot(s.paths.Content, oldPath) {
			plan.Missing++
			plan.Items = append(plan.Items, mediaLayoutChange{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, Action: "missing", Reason: "条目没有指向媒体目录内的文件"})
			continue
		}
		if medialayout.IsWorkPath(s.paths.Content, oldPath) {
			plan.Missing++
			plan.Items = append(plan.Items, mediaLayoutChange{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, Action: "missing", Reason: "条目指向下载工作区"})
			continue
		}
		st, err := os.Stat(oldPath)
		if err != nil || st.IsDir() {
			plan.Missing++
			plan.Items = append(plan.Items, mediaLayoutChange{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, Action: "missing", Reason: "文件不存在"})
			continue
		}
		display := filepath.Base(oldPath)
		desired := medialayout.FileName(row.Source, display)
		target := filepath.Join(s.paths.Content, desired)
		action := "move"
		if strings.EqualFold(filepath.Clean(target), filepath.Clean(oldPath)) {
			action = "already"
			plan.AlreadyFlat++
			used[normPath(target)] = true
			plan.Items = append(plan.Items, mediaLayoutChange{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, NewPath: target, Action: "already", Size: st.Size(), Mtime: st.ModTime().Format("2006-01-02 15:04:05")})
			continue
		}
		// 目标被占（磁盘上存在文件，或别的条目已经预定同名）时附加稳定 UID 后缀，绝不覆盖。
		if taken(target, used, owner, row.Token) || fileExists(target) {
			uid := row.UID
			if strings.TrimSpace(uid) == "" {
				uid = model.MediaUID(row.Source, row.SourceID, row.Token)
			}
			baseStem := medialayout.UniqueStem(row.Source, display, uid)
			candidate := baseStem + ".mp4"
			for n := 2; ; n++ {
				if !fileExists(filepath.Join(s.paths.Content, candidate)) && !used[normPath(filepath.Join(s.paths.Content, candidate))] {
					break
				}
				candidate = fmt.Sprintf("%s-%d.mp4", baseStem, n)
			}
			target = filepath.Join(s.paths.Content, candidate)
			plan.Renamed++
			action = "renamed"
		}
		used[normPath(target)] = true
		plan.ToMove++
		plan.Items = append(plan.Items, mediaLayoutChange{
			Token: row.Token, Title: row.Title, Source: row.Source,
			OldPath: oldPath, NewPath: target, Action: action,
			Size: st.Size(), Mtime: st.ModTime().Format("2006-01-02 15:04:05"),
		})
	}

	// 可续传的下载工作文件（.part 及分片状态）从旧落点搬到 .work/<uid>.mp4.part。
	if s.dl != nil && s.st != nil {
		if tasks, err := s.st.LoadTasks(); err == nil {
			for _, t := range tasks {
				switch strings.ToLower(strings.TrimSpace(t.State)) {
				case "queued", "paused", "downloading":
				default:
					continue
				}
				uid := taskUIDOf(t)
				if uid == "" {
					continue
				}
				_, oldPart := oldDownloadPaths(s.paths.Content, t)
				_, newPart := medialayout.WorkPath(s.paths.Content, uid)
				if normPath(oldPart) == normPath(newPart) {
					continue
				}
				for _, p := range []struct{ old, new string }{{oldPart, newPart}, {oldPart + ".json", newPart + ".json"}} {
					if !fileExists(p.old) {
						continue
					}
					newPath := p.new
					if fileExists(newPath) {
						plan.Parts = append(plan.Parts, mediaLayoutChange{Token: t.Token, Title: t.Name, OldPath: p.old, NewPath: newPath, Action: "conflict", Reason: "新工作区已有同名文件，未覆盖"})
						continue
					}
					plan.PartFiles++
					plan.Parts = append(plan.Parts, mediaLayoutChange{Token: t.Token, Title: t.Name, OldPath: p.old, NewPath: newPath, Action: "task"})
				}
			}
		}
	}
	return plan
}

func iifPath(p string) string { return strings.TrimSpace(p) }

func taken(target string, used map[string]bool, owner map[string]string, token string) bool {
	if used[normPath(target)] {
		return true
	}
	if tok, ok := owner[normPath(target)]; ok && tok != token {
		return true
	}
	if _, err := os.Stat(target); err == nil {
		// 目标位置已存在文件：只要它不是这个条目自己的旧路径，就算被占用。
		return true
	}
	return false
}

func (s *Server) mediaLayoutReport() mediaLayoutReport {
	rep := mediaLayoutReport{Plan: s.buildMediaLayoutPlan()}
	j, _ := s.loadMediaLayoutJournal()
	if j != nil {
		rep.Migration = j
		rep.MigrationActive = j.State == "running" || j.State == "failed"
	}
	if reason := s.layoutBlockReason(); reason != "" {
		rep.Blocked, rep.BlockReason = true, reason
	}
	return rep
}

// handleMediaLayoutStatus 返回当前布局计划与迁移日志摘要；不写文件。
func (s *Server) handleMediaLayoutStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "layout": s.mediaLayoutReport()})
}

// handleMediaLayoutApply 预演/执行/继续迁移。不会覆盖任何已有文件。
func (s *Server) handleMediaLayoutApply(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()

	var journal *mediaLayoutJournal
	j, err := s.loadMediaLayoutJournal()
	if err != nil {
		bad(w, err.Error())
		return
	}
	if j != nil && (j.State == "running" || j.State == "failed") {
		journal = j
	} else {
		plan := s.buildMediaLayoutPlan()
		if plan.ToMove == 0 && plan.PartFiles == 0 {
			bad(w, "没有需要迁移的文件：受管理的视频已经使用新布局")
			return
		}
		if reason := s.layoutBlockReason(); reason != "" {
			bad(w, reason)
			return
		}
		info, err := backup.Create(s.paths, s.st, "pre-layout")
		if err != nil {
			bad(w, "迁移前备份数据库失败: "+err.Error())
			return
		}
		journal = journalFromPlan(plan, info.Name)
		if err := s.saveMediaLayoutJournal(journal); err != nil {
			bad(w, "写入迁移日志失败: "+err.Error())
			return
		}
	}
	if reason := s.layoutBlockReason(); reason != "" {
		bad(w, reason)
		return
	}
	if err := s.saveMediaLayoutJournal(journal); err != nil {
		bad(w, "写入迁移日志失败: "+err.Error())
		return
	}
	s.runMediaLayoutJournal(journal, true)
	resp := map[string]any{"ok": true, "journal": journal, "layout": s.mediaLayoutReport()}
	if journal.State != "completed" {
		resp["ok"] = false
		resp["error"] = "布局迁移未完成，可在队列空闲后继续；已完成的文件不会重复处理"
	}
	writeJSON(w, http.StatusOK, resp)
}

func journalFromPlan(plan mediaLayoutPlan, backupName string) *mediaLayoutJournal {
	now := time.Now().Format("2006-01-02 15:04:05")
	j := &mediaLayoutJournal{
		Version: 1, ID: fmt.Sprintf("layout-%d", time.Now().UnixNano()), State: "running",
		StartedAt: now, Backup: backupName,
	}
	for _, it := range plan.Items {
		switch it.Action {
		case "move", "renamed":
			j.Items = append(j.Items, mediaLayoutItem{
				Token: it.Token, Source: it.Source, OldPath: it.OldPath, NewPath: it.NewPath,
				Size: it.Size, Mtime: it.Mtime, State: "pending",
			})
		}
	}
	seenTasks := map[string]bool{}
	for _, it := range plan.Parts {
		uid := ""
		if !seenTasks[it.Token] {
			seenTasks[it.Token] = true
		}
		j.Parts = append(j.Parts, mediaLayoutPart{
			Token: it.Token, UID: uid, OldPath: it.OldPath, NewPath: it.NewPath, State: "pending",
		})
	}
	return j
}

// runMediaLayoutJournal 逐项推进日志。返回本次提交（DB 已指向新位置）的条目数。
func (s *Server) runMediaLayoutJournal(j *mediaLayoutJournal, scanAfter bool) int {
	touched := 0
	now := func() string { return time.Now().Format("2006-01-02 15:04:05") }
	save := func() {
		if err := s.saveMediaLayoutJournal(j); err != nil {
			s.logbuf.Add("repair", "保存媒体布局日志失败: "+err.Error())
		}
	}
	rename := func(oldPath, newPath string) error {
		if normPath(oldPath) == normPath(newPath) {
			return nil
		}
		if _, err := os.Stat(newPath); err == nil {
			return fmt.Errorf("目标已存在，未覆盖: %s", newPath)
		}
		if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
			return err
		}
		var lastErr error
		for i := 0; i < 4; i++ {
			if err := os.Rename(oldPath, newPath); err == nil {
				return nil
			} else {
				lastErr = err
			}
			time.Sleep(150 * time.Millisecond)
		}
		return lastErr
	}

	for i := range j.Items {
		it := &j.Items[i]
		switch it.State {
		case "committed", "rolled_back", "skipped":
			continue
		case "conflict":
			continue
		}
		// 已经是 moved，或 pending/failed 但新位置已经有文件（上次写完日志前崩溃）。
		if fileExists(it.NewPath) && !fileExists(it.OldPath) {
			it.State = "moved"
		}
		if it.State == "moved" {
			if err := s.commitLayoutItem(it, now()); err != nil {
				it.State, it.Error = "failed", err.Error()
				save()
				continue
			}
			it.State, it.Error = "committed", ""
			save()
			touched++
			continue
		}
		// pending / failed：旧文件必须仍在。
		st, err := os.Stat(it.OldPath)
		if err != nil || st.IsDir() {
			if it.State != "pending" {
				// 之前已经失败过，保持失败原因；重试时源文件仍不存在则明确记录。
			}
			it.State, it.Error = "failed", "源文件不存在或不可读"
			save()
			continue
		}
		if fileExists(it.NewPath) {
			it.State, it.Error = "conflict", "新旧位置同时存在文件，未覆盖"
			save()
			continue
		}
		it.Size, it.Mtime = st.Size(), st.ModTime().Format("2006-01-02 15:04:05")
		if err := rename(it.OldPath, it.NewPath); err != nil {
			it.State, it.Error = "failed", err.Error()
			save()
			continue
		}
		it.State, it.Error = "moved", ""
		save()
		if err := s.commitLayoutItem(it, now()); err != nil {
			it.State, it.Error = "failed", err.Error()
			save()
			continue
		}
		it.State, it.Error = "committed", ""
		save()
		touched++
	}

	for i := range j.Parts {
		p := &j.Parts[i]
		if p.State == "moved" || p.State == "committed" || p.State == "conflict" || p.State == "rolled_back" {
			continue
		}
		if fileExists(p.NewPath) && !fileExists(p.OldPath) {
			p.State, p.Error = "moved", ""
			save()
			continue
		}
		if fileExists(p.NewPath) {
			p.State, p.Error = "conflict", "新工作区已有同名文件，未覆盖"
			save()
			continue
		}
		if !fileExists(p.OldPath) {
			// 源工作文件已经不在（下载器/用户清理），不能再继续。
			p.State, p.Error = "skipped", "旧工作文件已不存在"
			save()
			continue
		}
		if err := rename(p.OldPath, p.NewPath); err != nil {
			p.State, p.Error = "failed", err.Error()
			save()
			continue
		}
		p.State, p.Error = "moved", ""
		save()
	}

	failed := false
	for _, it := range j.Items {
		if it.State == "failed" || it.State == "conflict" || it.State == "pending" || it.State == "moved" {
			failed = true
		}
	}
	for _, p := range j.Parts {
		if p.State == "failed" || p.State == "conflict" || p.State == "pending" {
			failed = true
		}
	}
	if failed {
		j.State = "failed"
	} else {
		j.State = "completed"
		j.FinishedAt = now()
	}
	save()

	if scanAfter {
		s.reloadAfterLayout()
	}
	return touched
}

// commitLayoutItem 在文件已经移动到新位置后，把路径写回数据库与带路径的压缩任务记录。
func (s *Server) commitLayoutItem(it *mediaLayoutItem, now string) error {
	row, ok, err := s.st.GetRow(it.Token)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("台账条目已不存在")
	}
	st, err := os.Stat(it.NewPath)
	if err != nil || st.IsDir() {
		return errors.New("新位置文件不可读")
	}
	oldNorm, newNorm, curNorm := normPath(it.OldPath), normPath(it.NewPath), normPath(row.FilePath)
	if curNorm != newNorm && curNorm != oldNorm && curNorm != "" {
		return errors.New("条目路径已被其他操作修改，未覆盖")
	}
	size := fmt.Sprintf("%d", st.Size())
	date := st.ModTime().Format("2006-01-02 15:04:05")
	if curNorm != newNorm || row.FileName != filepath.Base(it.NewPath) || row.FileSize != size || row.FileDate != date {
		if err := s.st.SetMediaPath(row.Token, filepath.Base(it.NewPath), it.NewPath, size, date); err != nil {
			return err
		}
	}
	if err := s.st.RewriteMediaJobPaths(map[string]string{it.OldPath: it.NewPath}); err != nil {
		s.logbuf.Add("repair", "更新压缩任务路径失败: "+err.Error())
	}
	return nil
}

// reloadAfterLayout 迁移/撤销结束后刷新内存台账、索引、查重结果与概览。
func (s *Server) reloadAfterLayout() {
	if rows, err := s.st.LoadRows(); err == nil {
		s.mu.Lock()
		s.rows = rows
		s.rev++
		s.rowsRev++
		s.mu.Unlock()
		s.rebuildUIDs(rows)
	}
	_, _ = s.Scan(false)
	s.invalidateStorageOverview()
	s.dedupeMu.Lock()
	s.dedupeReport = nil
	s.dedupeMu.Unlock()
}

// handleMediaLayoutRollback 撤销最近一次布局迁移中仍保持迁移时状态的文件。
func (s *Server) handleMediaLayoutRollback(w http.ResponseWriter, r *http.Request) {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	j, err := s.loadMediaLayoutJournal()
	if err != nil {
		bad(w, err.Error())
		return
	}
	if j == nil {
		bad(w, "没有可撤销的布局迁移记录")
		return
	}
	if j.State == "rolled_back" {
		bad(w, "最近一次布局迁移已经撤销")
		return
	}
	if reason := s.layoutBlockReason(); reason != "" {
		bad(w, reason)
		return
	}
	restored, skipped := 0, 0
	for i := len(j.Items) - 1; i >= 0; i-- {
		it := &j.Items[i]
		if it.State != "committed" && it.State != "moved" && it.State != "failed" && it.State != "conflict" {
			continue
		}
		// 从未离开原位置（冲突/迁移失败）：对撤销而言已经处于原布局。
		if it.State == "conflict" || (it.State == "failed" && !fileExists(it.NewPath)) {
			if fileExists(it.OldPath) {
				it.State, it.Error = "rolled_back", ""
			} else {
				it.Error = "原位置与新位置都没有文件"
				skipped++
			}
			continue
		}
		if !fileExists(it.NewPath) {
			it.Error = "新位置文件不存在，无法撤销"
			skipped++
			continue
		}
		st, err := os.Stat(it.NewPath)
		if err != nil || st.IsDir() {
			it.Error = "新位置文件不可读，无法撤销"
			skipped++
			continue
		}
		if it.Size > 0 && st.Size() != it.Size {
			it.Error = "文件在迁移后被修改过（大小变化），未强行移回"
			skipped++
			continue
		}
		if fileExists(it.OldPath) {
			it.Error = "原位置已有文件，未覆盖"
			skipped++
			continue
		}
		row, ok, _ := s.st.GetRow(it.Token)
		if !ok || normPath(row.FilePath) != normPath(it.NewPath) {
			it.Error = "条目当前已指向其他文件，未撤销该项"
			skipped++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(it.OldPath), 0o755); err != nil {
			it.Error = "重建原目录失败: " + err.Error()
			skipped++
			continue
		}
		if err := os.Rename(it.NewPath, it.OldPath); err != nil {
			it.Error = "移回原位置失败: " + err.Error()
			skipped++
			continue
		}
		date := st.ModTime().Format("2006-01-02 15:04:05")
		if err := s.st.SetMediaPath(row.Token, filepath.Base(it.OldPath), it.OldPath, fmt.Sprintf("%d", st.Size()), date); err != nil {
			// 数据库没写回去：把文件移回来保持一致。
			_ = os.Rename(it.OldPath, it.NewPath)
			it.Error = "更新台账失败: " + err.Error()
			skipped++
			continue
		}
		_ = s.st.RewriteMediaJobPaths(map[string]string{it.NewPath: it.OldPath})
		it.State, it.Error = "rolled_back", ""
		restored++
	}
	for i := len(j.Parts) - 1; i >= 0; i-- {
		p := &j.Parts[i]
		if p.State == "conflict" || p.State == "failed" {
			if fileExists(p.OldPath) && !fileExists(p.NewPath) {
				p.State, p.Error = "rolled_back", ""
			}
			continue
		}
		if p.State != "moved" {
			continue
		}
		if !fileExists(p.NewPath) || fileExists(p.OldPath) {
			skipped++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p.OldPath), 0o755); err != nil {
			skipped++
			continue
		}
		if err := os.Rename(p.NewPath, p.OldPath); err != nil {
			skipped++
			continue
		}
		p.State, p.Error = "rolled_back", ""
	}
	if skipped == 0 {
		j.State = "rolled_back"
	} else {
		j.State = "failed"
	}
	j.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	if err := s.saveMediaLayoutJournal(j); err != nil {
		bad(w, "保存迁移日志失败: "+err.Error())
		return
	}
	s.reloadAfterLayout()
	s.logbuf.Add("repair", fmt.Sprintf("媒体布局撤销：移回 %d 个，跳过 %d 个", restored, skipped))
	writeJSON(w, http.StatusOK, map[string]any{"ok": skipped == 0, "restored": restored, "skipped": skipped, "journal": j, "layout": s.mediaLayoutReport()})
}

// resumeMediaLayout 在启动时续跑未完成的布局迁移日志；返回处理的条目数。
// 已移动但未写台账的项会补写台账；文件不存在的保持失败状态等待处理。
func (s *Server) resumeMediaLayout() int {
	s.mediaMu.Lock()
	defer s.mediaMu.Unlock()
	j, err := s.loadMediaLayoutJournal()
	if err != nil || j == nil {
		return 0
	}
	if j.State != "running" && j.State != "failed" {
		return 0
	}
	return s.runMediaLayoutJournal(j, false)
}

func (s *Server) handleMediaLayoutPreview(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "layout": s.mediaLayoutReport()})
}

// relinkMediaLocations 在数据库备份恢复后按稳定 UID 把台账重新指向磁盘上的实际文件。
// 位置对照表由恢复前的启动流程写入；只补文件字段，不改标题/分类/评分等业务字段，
// 也不删除任何文件。消费一次后清除对照表。
func (s *Server) relinkMediaLocations() int {
	locs := backup.PendingMediaLocations(s.paths)
	if len(locs) == 0 {
		return 0
	}
	defer backup.ClearMediaLocations(s.paths)
	byUID := make(map[string]backup.MediaLocation, len(locs))
	byToken := make(map[string]backup.MediaLocation, len(locs))
	for _, l := range locs {
		if l.UID != "" {
			byUID[strings.ToLower(l.UID)] = l
		}
		if l.Token != "" {
			byToken[strings.ToLower(l.Token)] = l
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	owned := make(map[string]bool, len(s.rows))
	for i := range s.rows {
		if p := normPath(s.rows[i].FilePath); p != "" {
			owned[p] = true
		}
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	var dirty []model.Row
	for i := range s.rows {
		r := &s.rows[i]
		if p := strings.TrimSpace(r.FilePath); p != "" && fileExists(p) {
			continue
		}
		uid := strings.TrimSpace(r.UID)
		if uid == "" {
			uid = model.MediaUID(r.Source, r.SourceID, r.Token)
		}
		loc, ok := byUID[strings.ToLower(uid)]
		if !ok {
			loc, ok = byToken[strings.ToLower(r.Token)]
		}
		if !ok || loc.Path == "" || !fileExists(loc.Path) || owned[normPath(loc.Path)] {
			continue
		}
		st, err := os.Stat(loc.Path)
		if err != nil || st.IsDir() {
			continue
		}
		r.FilePath = loc.Path
		r.FileName = filepath.Base(loc.Path)
		r.FileSize = fmt.Sprintf("%d", st.Size())
		r.FileDate = st.ModTime().Format("2006-01-02 15:04:05")
		if r.Status == "" || r.Status == "new" {
			r.Status, r.Note = "done", "auto:file"
		}
		if r.FileAddedAt == "" {
			r.FileAddedAt = now
		}
		owned[normPath(loc.Path)] = true
		dirty = append(dirty, *r)
	}
	if len(dirty) > 0 {
		if err := s.st.UpsertRows(dirty); err != nil {
			s.logbuf.Add("repair", "恢复媒体位置写台账失败: "+err.Error())
			return 0
		}
	}
	return len(dirty)
}
