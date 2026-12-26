package model

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Row 是台账的一行。字段顺序与 data.db 的 items 表、ledger.csv 表头完全一致，
// 新增列只追加在末尾（兼容旧 34 列数据）。
// 前 34 列与旧版（PowerShell）和前端共同依赖的硬契约一致；新列只追加在末尾。
type Row struct {
	Token           string   `json:"token"`
	Status          string   `json:"status"`
	Fav             string   `json:"fav"`
	Rank            string   `json:"rank"`
	Page            string   `json:"page"`
	Duration        string   `json:"duration"`
	Seconds         string   `json:"seconds"`
	Res             string   `json:"res"`
	Views           string   `json:"views"`
	Likes           string   `json:"likes"`
	Uploaded        string   `json:"uploaded"`
	URL             string   `json:"url"`
	PageURL         string   `json:"page_url"`
	Site            string   `json:"site"`
	Source          string   `json:"source"`
	SourceID        string   `json:"source_id"`
	Title           string   `json:"title"`
	CoverURL        string   `json:"cover_url"`
	DownloadKind    string   `json:"download_kind"`
	DownloadHeaders string   `json:"download_headers"`
	Extra           string   `json:"extra"`
	FirstSeen       string   `json:"first_seen"`
	LastSeen        string   `json:"last_seen"`
	SentAt          string   `json:"sent_at"`
	Note            string   `json:"note"`
	FileName        string   `json:"file_name"`
	FilePath        string   `json:"file_path"`
	FileSize        string   `json:"file_size"`
	FileDate        string   `json:"file_date"`
	PlayCount       string   `json:"play_count"`
	LastPlay        string   `json:"last_play"`
	Rating          string   `json:"rating"`
	RecycledAt      string   `json:"recycled_at"`
	RecycledFrom    string   `json:"recycled_from"`
	FileAddedAt     string   `json:"file_added_at"`
	Engine          string   `json:"engine,omitempty"`
	Origin          string   `json:"origin,omitempty"`
	Tags            []TagRef `json:"tags,omitempty"`
	// UID 是稳定媒体身份，不属于 35 列 DB 契约；仅随 JSON/CSV 导出。
	UID string `json:"uid,omitempty"`
	// Cover 是派生字段，不写入 items；由封面资产表填充。
	Cover *CoverRef `json:"cover,omitempty"`
	// Preview 是短视频动图引用，由 preview_assets 填充。
	Preview *PreviewRef `json:"preview,omitempty"`
}

// PreviewRef 是前端悬停预览所需的引用。
type PreviewRef struct {
	UID     string `json:"uid,omitempty"`
	State   string `json:"state"` // queued | fetching | ready | retry | failed | unavailable
	Format  string `json:"format,omitempty"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
}

// CoverRef 是前端渲染封面所需的唯一引用。
type CoverRef struct {
	UID     string `json:"uid,omitempty"`
	State   string `json:"state"` // ready | queued | fetching | retry | failed | unavailable
	Version string `json:"version,omitempty"`
	URL     string `json:"url,omitempty"`
	Error   string `json:"error,omitempty"`
}

// TagRef 是媒体库条目携带的标签。
type TagRef struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Columns 是 items 表的列名，顺序与 Row 字段一致。
// MediaUID returns a stable media identity independent of the mutable token.
// It is used for media filenames and survives source-token migrations.
func MediaUID(source, sourceID, token string) string {
	// Rows without a native id keep the legacy token-based filename.
	if strings.TrimSpace(sourceID) == "" {
		return strings.TrimSpace(token)
	}
	key := strings.ToLower(strings.TrimSpace(source)) + "\x00" + strings.TrimSpace(sourceID)
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

var Columns = []string{
	"token", "status", "fav", "rank", "page",
	"duration", "seconds", "res", "views", "likes",
	"uploaded", "url", "page_url", "site", "source",
	"source_id", "title", "cover_url", "download_kind", "download_headers",
	"extra", "first_seen", "last_seen", "sent_at", "note",
	"file_name", "file_path", "file_size", "file_date", "play_count",
	"last_play", "rating", "recycled_at", "recycled_from", "file_added_at",
	"engine", "origin",
}

// Header 是 ledger.csv 的表头。前 35 列与旧版逐字段一致，uid 追加在末尾。
var Header = append(append([]string{}, Columns...), "uid")

// Ptrs 返回 35 个字段的扫描目标，供 database/sql 按列顺序 Scan。
func (r *Row) Ptrs() []any {
	return []any{
		&r.Token, &r.Status, &r.Fav, &r.Rank, &r.Page,
		&r.Duration, &r.Seconds, &r.Res, &r.Views, &r.Likes,
		&r.Uploaded, &r.URL, &r.PageURL, &r.Site, &r.Source,
		&r.SourceID, &r.Title, &r.CoverURL, &r.DownloadKind, &r.DownloadHeaders,
		&r.Extra, &r.FirstSeen, &r.LastSeen, &r.SentAt, &r.Note,
		&r.FileName, &r.FilePath, &r.FileSize, &r.FileDate, &r.PlayCount,
		&r.LastPlay, &r.Rating, &r.RecycledAt, &r.RecycledFrom, &r.FileAddedAt,
		&r.Engine, &r.Origin,
	}
}

// Values 返回 35 个字段的值，供 INSERT/UPDATE 使用。
func (r *Row) Values() []any {
	return []any{
		r.Token, r.Status, r.Fav, r.Rank, r.Page,
		r.Duration, r.Seconds, r.Res, r.Views, r.Likes,
		r.Uploaded, r.URL, r.PageURL, r.Site, r.Source,
		r.SourceID, r.Title, r.CoverURL, r.DownloadKind, r.DownloadHeaders,
		r.Extra, r.FirstSeen, r.LastSeen, r.SentAt, r.Note,
		r.FileName, r.FilePath, r.FileSize, r.FileDate, r.PlayCount,
		r.LastPlay, r.Rating, r.RecycledAt, r.RecycledFrom, r.FileAddedAt,
		r.Engine, r.Origin,
	}
}

// DeletedToken 是彻底删除记录（deleted.json / deleted_tokens 表）。
// RankChart 是一个可抓取的榜单定义。
type RankChart struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Provider    string `json:"provider"`
	Engine      string `json:"engine"` // ytdlp | bilibili | rule
	Kind        string `json:"kind"`   // numeric | curated | latest
	Period      string `json:"period,omitempty"`
	Region      string `json:"region,omitempty"`
	Category    string `json:"category,omitempty"`
	URLTemplate string `json:"urlTemplate,omitempty"`
	Config      string `json:"config,omitempty"`
	SourceID    string `json:"sourceId,omitempty"`
	ChartKey    string `json:"chartKey,omitempty"`
	Origin      string `json:"origin,omitempty"`
	// AutoMode 控制抓取成功后的自动处理：off | inbox | download。
	AutoMode string `json:"autoMode,omitempty"`
	Enabled  bool   `json:"enabled"`
	Favorite bool   `json:"favorite,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	// Deleted 区分“用户删除”和“源/rank 暂时移除”；后者在源恢复时重新可见。
	Deleted   bool   `json:"deleted,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// RankEntry 是某次榜单快照里的一个条目。
type RankEntry struct {
	Rank     int     `json:"rank"`
	Token    string  `json:"token"`
	UID      string  `json:"uid,omitempty"`
	Title    string  `json:"title,omitempty"`
	PageURL  string  `json:"pageUrl,omitempty"`
	CoverURL string  `json:"coverUrl,omitempty"`
	Score    float64 `json:"score,omitempty"`
	Extra    string  `json:"extra,omitempty"`
}

// RankSnapshot 是不可变的榜单抓取结果。
type RankSnapshot struct {
	ID         int64       `json:"id"`
	ChartID    string      `json:"chartId"`
	CapturedAt string      `json:"capturedAt"`
	Status     string      `json:"status"` // ok | partial | failed
	Total      int         `json:"total"`
	Hash       string      `json:"hash,omitempty"`
	Error      string      `json:"error,omitempty"`
	JobID      string      `json:"jobId,omitempty"`
	Entries    []RankEntry `json:"entries,omitempty"`
}

type DeletedToken struct {
	Token     string `json:"token"`
	Source    string `json:"source"`
	Title     string `json:"title"`
	DeletedAt string `json:"deletedAt"`
	// UID 是稳定媒体身份；token 迁移后仍用它阻止条目被重新抓回。
	UID string `json:"uid,omitempty"`
}

// Collection 是合集。
type Collection struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Color      string `json:"color"`
	CoverToken string `json:"coverToken,omitempty"`
	Count      int    `json:"count"`
	CreatedAt  string `json:"createdAt,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
	LastUsedAt string `json:"lastUsedAt,omitempty"`
}

// LinkCandidate 是链接收件箱里的一条候选；确认后才进入台账/下载。
// InboxItem 是统一待入库项：链接、榜单条目、列表抓取结果都先落在这里。
type InboxItem struct {
	ID          int64     `json:"id"`
	DedupeKey   string    `json:"-"`
	Kind        string    `json:"kind"` // link | chart | list | url
	BatchID     string    `json:"batchId"`
	BatchName   string    `json:"batchName,omitempty"`
	URL         string    `json:"url"`
	Source      string    `json:"source"`
	SourceID    string    `json:"sourceId,omitempty"`
	Engine      string    `json:"engine,omitempty"`
	Origin      string    `json:"origin,omitempty"`
	ChartID     string    `json:"chartId,omitempty"`
	ChartKey    string    `json:"chartKey,omitempty"`
	Rank        string    `json:"rank,omitempty"`
	Title       string    `json:"title,omitempty"`
	PageURL     string    `json:"pageUrl,omitempty"`
	MediaURL    string    `json:"mediaUrl,omitempty"`
	CoverURL    string    `json:"coverUrl,omitempty"`
	Duration    string    `json:"duration,omitempty"`
	Seconds     string    `json:"seconds,omitempty"`
	Token       string    `json:"token,omitempty"`
	UID         string    `json:"uid,omitempty"`
	Cover       *CoverRef `json:"cover,omitempty"`
	Size        int64     `json:"size,omitempty"`
	ContentType string    `json:"contentType,omitempty"`
	Mode        string    `json:"mode,omitempty"`
	Online      bool      `json:"online"`
	Range       bool      `json:"range"`
	ProbeError  string    `json:"probeError,omitempty"`
	Error       string    `json:"error,omitempty"`
	Status      string    `json:"status"` // pending | queued | added | ignored | failed
	// DownloadState/FileState 是只读派生状态，用于展示“入库后有没有真正下载成功”。
	DownloadState string `json:"downloadState,omitempty"`
	FileState     string `json:"fileState,omitempty"`
	HasRow        bool   `json:"hasRow"`
	RowJSON       string `json:"-"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// LinkCandidate 保留旧名字，API/测试兼容；实际存储统一为 InboxItem。
type LinkCandidate = InboxItem

// DownloadTask 是一条下载任务（持久化在 download_tasks 表）。
type DownloadTask struct {
	Token    string `json:"token"`
	UID      string `json:"uid,omitempty"`
	Source   string `json:"source"`
	SourceID string `json:"sourceId"`
	URL      string `json:"url"`
	Mode     string `json:"mode"` // http | hls | ytdlp | torrent
	// Quality 是 yt-dlp 画质上限（best/2160/1440/1080/720/480）；空表示跟随设置。
	Quality      string `json:"quality,omitempty"`
	Files        []int  `json:"files,omitempty"`
	Name         string `json:"name,omitempty"`
	Headers      string `json:"headers"` // JSON: {"Referer":"..."}
	UseAuth      bool   `json:"useAuth"`
	RefreshOn410 bool   `json:"refreshOn410"`
	Engine       string `json:"engine,omitempty"`
	Origin       string `json:"origin,omitempty"`
	State        string `json:"state"` // queued | downloading | paused | done | failed | cancelled
	Bytes        int64  `json:"bytes"`
	Total        int64  `json:"total"`
	Error        string `json:"error"`
	AddedAt      string `json:"addedAt"`
	StartedAt    string `json:"startedAt"`
	FinishedAt   string `json:"finishedAt"`
	History      bool   `json:"history"`
}
