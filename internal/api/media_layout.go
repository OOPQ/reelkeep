package api

import (
	"fmt"
	"net/http"

	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/medialayout/migrate"
)

// 媒体布局迁移：把 data.db 指向的旧布局视频（media/<source>/x.mp4、
// media/<engine>/<source>/<uid>.mp4）移动为扁平 media/<source>@<展示名>.mp4。
//
// 计划、执行、续跑与回滚逻辑在 internal/medialayout/migrate；
// 这里只保留 HTTP 入口、阻塞检查（下载/压缩状态）与迁移前数据库备份。
// 这是唯一会批量搬动成品视频的入口：可预演、先备份数据库、逐项写日志、
// 中断后可在启动/再次执行时续跑，也可撤销尚未被后续操作改动的项。
// 未登记的文件、导出、缓存、压缩备份、隔离区与回收站内容不参与迁移。

type mediaLayoutItem = migrate.Item
type mediaLayoutPart = migrate.Part
type mediaLayoutJournal = migrate.Journal
type mediaLayoutChange = migrate.Change
type mediaLayoutPlan = migrate.Plan
type mediaLayoutReport = migrate.Report

func (s *Server) loadMediaLayoutJournal() (*mediaLayoutJournal, error) {
	return s.layout.LoadJournal()
}

func (s *Server) saveMediaLayoutJournal(j *mediaLayoutJournal) error {
	return s.layout.SaveJournal(j)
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

func (s *Server) mediaLayoutReport() mediaLayoutReport {
	return s.layout.Report(s.layoutBlockReason())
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
		plan := s.layout.BuildPlan()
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
		journal = migrate.JournalFromPlan(plan, info.Name)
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
	s.layout.Run(journal, true)
	resp := map[string]any{"ok": true, "journal": journal, "layout": s.mediaLayoutReport()}
	if journal.State != "completed" {
		resp["ok"] = false
		resp["error"] = "布局迁移未完成，可在队列空闲后继续；已完成的文件不会重复处理"
	}
	writeJSON(w, http.StatusOK, resp)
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
	restored, skipped := s.layout.Rollback(j)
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
	return s.layout.Run(j, false)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	dirty, n := migrate.Relink(locs, s.rows)
	if len(dirty) > 0 {
		if err := s.st.UpsertRows(dirty); err != nil {
			s.logbuf.Add("repair", "恢复媒体位置写台账失败: "+err.Error())
			return 0
		}
	}
	return n
}
