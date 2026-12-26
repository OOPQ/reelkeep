package backup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/model"
)

// MediaLocation 是恢复数据库前，某个媒体当前（恢复前）的实际文件位置。
// 数据库备份通常早于文件布局变化或媒体下载；恢复旧库后按稳定 UID 用它找回文件。
type MediaLocation struct {
	UID      string `json:"uid"`
	Token    string `json:"token,omitempty"`
	Source   string `json:"source,omitempty"`
	SourceID string `json:"sourceId,omitempty"`
	Path     string `json:"path"`
	Size     int64  `json:"size,omitempty"`
}

func mediaLocationsPath(paths config.Paths) string {
	return filepath.Join(paths.DataDir, "media-relink.json")
}

// LocationsFromRows 把台账里所有有文件位置的条目转成恢复对照表。
func LocationsFromRows(rows []model.Row) []MediaLocation {
	out := make([]MediaLocation, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		p := strings.TrimSpace(r.FilePath)
		if p == "" {
			continue
		}
		uid := strings.TrimSpace(r.UID)
		if uid == "" {
			uid = model.MediaUID(r.Source, r.SourceID, r.Token)
		}
		if uid == "" {
			continue
		}
		st, _ := os.Stat(p)
		loc := MediaLocation{UID: uid, Token: r.Token, Source: r.Source, SourceID: r.SourceID, Path: p}
		if st != nil && !st.IsDir() {
			loc.Size = st.Size()
		}
		out = append(out, loc)
	}
	return out
}

// SaveMediaLocations 在恢复备份前保存当前媒体位置对照表。
func SaveMediaLocations(paths config.Paths, locs []MediaLocation) error {
	b, err := json.MarshalIndent(locs, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(paths.DataDir, 0o755); err != nil {
		return err
	}
	p := mediaLocationsPath(paths)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// PendingMediaLocations 读取尚未消费的位置对照表；不存在时返回 nil。
func PendingMediaLocations(paths config.Paths) []MediaLocation {
	b, err := os.ReadFile(mediaLocationsPath(paths))
	if err != nil {
		return nil
	}
	var out []MediaLocation
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

// ClearMediaLocations 在对照表被处理后删除它。
func ClearMediaLocations(paths config.Paths) {
	_ = os.Remove(mediaLocationsPath(paths))
}
