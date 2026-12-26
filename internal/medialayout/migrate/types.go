// Package migrate 负责媒体布局迁移：把旧布局视频搬成扁平布局，并维护可续跑/可撤销的迁移日志。
//
// 它不直接处理 HTTP；api 层只负责阻塞检查、备份与响应拼装。
package migrate

// JournalName 是迁移日志在 data 目录下的文件名。
const JournalName = "media-layout.json"

// Item 是迁移日志里的一个成品视频条目。
type Item struct {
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

// Part 是迁移日志里的一个下载工作文件（.part 及分片状态）。
type Part struct {
	Token   string `json:"token,omitempty"`
	UID     string `json:"uid,omitempty"`
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
}

// Journal 是一次布局迁移的持久化日志，支持中断续跑与撤销。
type Journal struct {
	Version    int    `json:"version"`
	ID         string `json:"id"`
	State      string `json:"state"` // running | completed | failed | rolled_back
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt,omitempty"`
	Backup     string `json:"backup,omitempty"`
	Items      []Item `json:"items"`
	Parts      []Part `json:"parts,omitempty"`
}

// Change 是布局计划里的一项（尚未执行）。
type Change struct {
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

// Plan 是按当前台账、磁盘与下载任务计算出的布局迁移计划（只读）。
type Plan struct {
	GeneratedAt string   `json:"generatedAt"`
	Total       int      `json:"total"`
	AlreadyFlat int      `json:"alreadyFlat"`
	ToMove      int      `json:"toMove"`
	Renamed     int      `json:"renamed"`
	Missing     int      `json:"missing"`
	PartFiles   int      `json:"partFiles"`
	Items       []Change `json:"items"`
	Parts       []Change `json:"partItems"`
}

// Report 是维护中心「文件布局」页展示的完整状态。
type Report struct {
	Plan            Plan     `json:"plan"`
	Blocked         bool     `json:"blocked"`
	BlockReason     string   `json:"blockReason,omitempty"`
	Migration       *Journal `json:"migration,omitempty"`
	MigrationActive bool     `json:"migrationActive"`
}
