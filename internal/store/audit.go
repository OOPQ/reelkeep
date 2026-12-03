package store

import (
	"fmt"
	"strings"
	"time"
)

// MaintenanceIssue is one cross-table integrity check result.
type MaintenanceIssue struct {
	Key      string   `json:"key"`
	Severity string   `json:"severity"`
	Count    int      `json:"count"`
	Detail   string   `json:"detail"`
	Samples  []string `json:"samples,omitempty"`
}

// MaintenanceReport is a read-only snapshot of data that may need attention.
type MaintenanceReport struct {
	GeneratedAt string             `json:"generatedAt"`
	Issues      []MaintenanceIssue `json:"issues"`
	Warnings    []string           `json:"warnings,omitempty"`
}

func (s *Store) auditCheck(key, severity, detail, query string, args ...any) (MaintenanceIssue, string) {
	issue := MaintenanceIssue{Key: key, Severity: severity, Detail: detail}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM ("+query+")", args...).Scan(&issue.Count); err != nil {
		return issue, fmt.Sprintf("%s: %v", key, err)
	}
	if issue.Count == 0 {
		return issue, ""
	}
	rows, err := s.db.Query("SELECT * FROM ("+query+") LIMIT 5", args...)
	if err != nil {
		return issue, fmt.Sprintf("%s sample: %v", key, err)
	}
	defer rows.Close()
	for rows.Next() {
		var sample string
		if err := rows.Scan(&sample); err == nil && strings.TrimSpace(sample) != "" {
			issue.Samples = append(issue.Samples, sample)
		}
	}
	if err := rows.Err(); err != nil {
		return issue, fmt.Sprintf("%s sample: %v", key, err)
	}
	return issue, ""
}

// MaintenanceAudit checks relationships that do not have database foreign keys.
// It is read-only; repairs should be explicit, separate operations.
func (s *Store) MaintenanceAudit() (MaintenanceReport, error) {
	report := MaintenanceReport{GeneratedAt: time.Now().Format("2006-01-02 15:04:05")}
	inboxCutoff := time.Now().AddDate(0, 0, -30).Format("2006-01-02 15:04:05")
	downloadCutoff := time.Now().Add(-6 * time.Hour).Format("2006-01-02 15:04:05")

	checks := []struct {
		key      string
		severity string
		detail   string
		query    string
		args     []any
	}{
		{
			key: "done_item_without_file", severity: "warning",
			detail: "状态为 done 但缺少文件路径或文件名。",
			query:  `SELECT token FROM items WHERE status='done' AND (COALESCE(file_path,'')='' OR COALESCE(file_name,'')='')`,
		},
		{
			key: "added_inbox_missing_item", severity: "error",
			detail: "待入库标记为 added，但媒体库找不到对应条目。",
			query: `SELECT token FROM inbox_items it WHERE it.status='added' AND it.token <> ''
				AND NOT EXISTS (SELECT 1 FROM items i WHERE i.token=it.token
					OR (it.uid <> '' AND i.uid=it.uid))`,
		},
		{
			key: "pending_inbox_has_item", severity: "error",
			detail: "采集箱仍为 pending/queued，但媒体库已有同 token 条目。",
			query: `SELECT it.token FROM inbox_items it WHERE it.status IN ('pending','queued') AND it.token <> ''
				AND EXISTS (SELECT 1 FROM items i WHERE i.token=it.token
					OR (it.uid <> '' AND i.uid=it.uid))`,
		},
		{
			key: "added_item_without_download", severity: "warning",
			detail: "媒体库条目没有文件，也没有排队中/下载中/已完成的任务。",
			query: `SELECT i.token FROM items i WHERE COALESCE(i.file_path,'')='' AND COALESCE(i.file_name,'')=''
				AND NOT EXISTS (SELECT 1 FROM download_tasks d
					WHERE (d.token=i.token OR (d.item_uid <> '' AND d.item_uid=i.uid))
					AND d.state IN ('queued','downloading','paused','done'))`,
		},
		{
			key: "stale_pending_inbox", severity: "warning",
			detail: "待入库停留超过 30 天，可能已经不再需要。",
			query:  `SELECT token FROM inbox_items WHERE status='pending' AND updated_at < ?`,
			args:   []any{inboxCutoff},
		},
		{
			key: "done_download_missing_item", severity: "warning",
			detail: "下载任务已完成，但媒体库没有对应条目。",
			query: `SELECT token FROM download_tasks d WHERE d.state='done'
				AND NOT EXISTS (SELECT 1 FROM items i WHERE i.token=d.token
					OR (d.item_uid <> '' AND i.uid=d.item_uid))`,
		},
		{
			key: "stale_downloading_task", severity: "error",
			detail: "下载任务长时间停留在 downloading，可能进程已退出。",
			query: `SELECT token FROM download_tasks WHERE state='downloading'
				AND started_at <> '' AND started_at < ?`,
			args: []any{downloadCutoff},
		},
		{
			key: "orphan_item_tag", severity: "error",
			detail: "标签关联指向不存在的条目。",
			query: `SELECT it.token FROM item_tags it WHERE NOT EXISTS (
				SELECT 1 FROM items i WHERE i.token=it.token
					OR (it.item_uid <> '' AND i.uid=it.item_uid))`,
		},
		{
			key: "orphan_collection_item", severity: "error",
			detail: "合集关联指向不存在的条目。",
			query: `SELECT ci.token FROM collection_items ci WHERE NOT EXISTS (
				SELECT 1 FROM items i WHERE i.token=ci.token
					OR (ci.item_uid <> '' AND i.uid=ci.item_uid))`,
		},
		{
			key: "orphan_rank_entry", severity: "error",
			detail: "榜单条目对应的快照已不存在。",
			query: `SELECT re.token FROM rank_entries re WHERE NOT EXISTS (
				SELECT 1 FROM rank_snapshots rs WHERE rs.id=re.snapshot_id)`,
		},
		{
			key: "orphan_cover_task", severity: "warning",
			detail: "封面任务指向不存在的条目。",
			query: `SELECT c.token FROM cover_tasks c WHERE NOT EXISTS (
				SELECT 1 FROM items i WHERE i.token=c.token)`,
		},
	}

	for _, check := range checks {
		issue, warning := s.auditCheck(check.key, check.severity, check.detail, check.query, check.args...)
		report.Issues = append(report.Issues, issue)
		if warning != "" {
			report.Warnings = append(report.Warnings, warning)
		}
	}
	return report, nil
}
