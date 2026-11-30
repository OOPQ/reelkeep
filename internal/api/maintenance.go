package api

import (
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/OOPQ/reelkeep/internal/backup"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/scan"
	"github.com/OOPQ/reelkeep/internal/store"
)

type storageOverview struct {
	GeneratedAt      string                  `json:"generatedAt"`
	Disk             storageDisk             `json:"disk"`
	Library          storageLibrary          `json:"library"`
	Dedupe           storageDedupe           `json:"dedupe"`
	Health           storageHealth           `json:"health"`
	Transcode        storageTranscode        `json:"transcode"`
	Backups          storageBackups          `json:"backups"`
	Audit            store.MaintenanceReport `json:"audit"`
	ReclaimableBytes int64                   `json:"reclaimableBytes"`
}

type storageDisk struct {
	MediaBytes            int64 `json:"mediaBytes"`
	MediaFiles            int   `json:"mediaFiles"`
	DBBytes               int64 `json:"dbBytes"`
	WALBytes              int64 `json:"walBytes"`
	CoverBytes            int64 `json:"coverBytes"`
	ThumbBytes            int64 `json:"thumbBytes"`
	PreviewBytes          int64 `json:"previewBytes"`
	SnapshotBytes         int64 `json:"snapshotBytes"`
	TranscodeBackupBytes  int64 `json:"transcodeBackupBytes"`
	TranscodeStagingBytes int64 `json:"transcodeStagingBytes"`
	DBBackupBytes         int64 `json:"dbBackupBytes"`
	TotalBytes            int64 `json:"totalBytes"`
}

type storageLibrary struct {
	Total    int `json:"total"`
	Done     int `json:"done"`
	Missing  int `json:"missing"`
	Recycled int `json:"recycled"`
	Failed   int `json:"failed"`
}

type storageDedupe struct {
	Available        bool   `json:"available"`
	Groups           int    `json:"groups"`
	Items            int    `json:"items"`
	ReclaimableBytes int64  `json:"reclaimableBytes"`
	LastScan         string `json:"lastScan"`
}

type storageHealth struct {
	Issues      int    `json:"issues"`
	Orphans     int    `json:"orphans"`
	OrphanBytes int64  `json:"orphanBytes"`
	Missing     int    `json:"missing"`
	ScannedAt   string `json:"scannedAt"`
}

type storageTranscode struct {
	Jobs        int   `json:"jobs"`
	SavedBytes  int64 `json:"savedBytes"`
	BackupJobs  int   `json:"backupJobs"`
	BackupBytes int64 `json:"backupBytes"`
	StaleBytes  int64 `json:"staleBytes"`
}

type storageBackups struct {
	Count  int    `json:"count"`
	Bytes  int64  `json:"bytes"`
	Latest string `json:"latest"`
}

func (s *Server) handleMaintenanceAudit(w http.ResponseWriter, r *http.Request) {
	report, err := s.st.MaintenanceAudit()
	if err != nil {
		bad(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "report": report})
}

func (s *Server) handleMaintenanceOverview(w http.ResponseWriter, r *http.Request) {
	s.overviewMu.Lock()
	if s.overview != nil && time.Since(s.overviewAt) < 10*time.Second {
		overview := s.overview
		s.overviewMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "overview": overview})
		return
	}
	s.overviewMu.Unlock()

	overview := s.buildStorageOverview()
	s.overviewMu.Lock()
	s.overview = &overview
	s.overviewAt = time.Now()
	s.overviewMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "overview": overview})
}

func (s *Server) invalidateStorageOverview() {
	s.overviewMu.Lock()
	s.overview = nil
	s.overviewMu.Unlock()
}

func (s *Server) buildStorageOverview() storageOverview {
	out := storageOverview{GeneratedAt: time.Now().Format("2006-01-02 15:04:05")}

	s.mu.RLock()
	rawRows := append([]model.Row(nil), s.rows...)
	idx := s.index
	coverMissing := s.coverMissing
	s.mu.RUnlock()

	for _, f := range idx.Files {
		out.Disk.MediaBytes += f.Size
	}
	out.Disk.MediaFiles = len(idx.Files)

	out.Disk.DBBytes = fileSize(s.paths.Database)
	out.Disk.WALBytes = fileSize(s.paths.Database + "-wal")
	out.Disk.CoverBytes, _ = dirUsage(s.paths.Covers)
	out.Disk.ThumbBytes, _ = dirUsage(s.paths.Thumbs)
	out.Disk.PreviewBytes, _ = dirUsage(s.paths.Previews)
	out.Disk.SnapshotBytes, _ = dirUsage(s.paths.Snapshots)
	out.Disk.TranscodeBackupBytes, _ = dirUsage(filepath.Join(s.paths.Root, "cache", "transcode-backups"))
	out.Disk.TranscodeStagingBytes, _ = dirUsage(filepath.Join(s.paths.Root, "cache", "transcode-staging"))
	out.Disk.DBBackupBytes, _ = dirUsage(backup.Dir(s.paths))
	out.Disk.TotalBytes = out.Disk.MediaBytes + out.Disk.DBBytes + out.Disk.WALBytes + out.Disk.CoverBytes +
		out.Disk.ThumbBytes + out.Disk.PreviewBytes + out.Disk.SnapshotBytes + out.Disk.TranscodeBackupBytes +
		out.Disk.TranscodeStagingBytes + out.Disk.DBBackupBytes

	stats := statsFrom(rawRows, idx, coverMissing, s.paths.LedgerCSV, s.paths.Content)
	out.Library = storageLibrary{
		Total: stats.Total, Done: stats.Done, Missing: stats.Missing,
		Recycled: stats.Recycled, Failed: stats.Failed,
	}

	out.Dedupe = s.dedupeOverview()
	out.Health = s.healthOverview(rawRows, idx, stats.Missing)
	out.Transcode = s.transcodeOverview()
	out.Backups = storageBackups{}
	for _, item := range backup.List(s.paths) {
		out.Backups.Count++
		out.Backups.Bytes += item.Size
		if out.Backups.Latest == "" {
			out.Backups.Latest = item.ModifiedAt
		}
	}
	if report, err := s.st.MaintenanceAudit(); err == nil {
		out.Audit = report
	}

	cutoff := time.Now().AddDate(0, 0, -7)
	stale, _ := dirUsageOlderThan(filepath.Join(s.paths.Root, "cache", "transcode-backups"), cutoff)
	out.Transcode.StaleBytes = stale
	out.ReclaimableBytes = out.Dedupe.ReclaimableBytes + out.Health.OrphanBytes + stale
	return out
}

func (s *Server) dedupeOverview() storageDedupe {
	s.dedupeMu.Lock()
	job := s.dedupeEngine
	report := s.dedupeReport
	s.dedupeMu.Unlock()

	out := storageDedupe{Available: job.Available}
	if report == nil {
		return out
	}
	out.LastScan = report.GeneratedAt
	s.cfgMu.Lock()
	keepPolicy := s.settings.DedupeKeepPolicy
	protectedDirs := append([]string(nil), s.settings.DedupeProtectedDirs...)
	referenceOnly := s.settings.DedupeReferenceOnly
	s.cfgMu.Unlock()
	groups, stats := s.visibleDedupeGroups(report.Groups, keepPolicy, protectedDirs, referenceOnly)
	out.Groups, out.Items = stats.Groups, stats.Items
	for _, group := range groups {
		for _, item := range group.Items {
			if !item.Suggested {
				out.ReclaimableBytes += item.Size
			}
		}
	}
	return out
}

func (s *Server) healthOverview(rows []model.Row, idx scan.Index, missing int) storageHealth {
	out := storageHealth{Missing: missing}
	for _, orphan := range scan.OrphansFromIndex(idx, rows) {
		out.Orphans++
		out.OrphanBytes += orphan.Size
	}
	s.healthMu.Lock()
	if report := s.healthReport; report != nil {
		out.Issues = len(report.Issues)
		out.ScannedAt = report.ScannedAt
	}
	s.healthMu.Unlock()
	return out
}

func (s *Server) transcodeOverview() storageTranscode {
	summary, err := s.st.MediaJobSummary()
	if err != nil {
		return storageTranscode{}
	}
	bytes, _ := dirUsage(filepath.Join(s.paths.Root, "cache", "transcode-backups"))
	return storageTranscode{
		Jobs: summary.Jobs, SavedBytes: summary.SavedBytes,
		BackupJobs: summary.BackupJobs, BackupBytes: bytes,
	}
}

func dirUsage(dir string) (int64, int) {
	var bytes int64
	var files int
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			bytes += info.Size()
			files++
		}
		return nil
	})
	return bytes, files
}

func dirUsageOlderThan(dir string, cutoff time.Time) (int64, int) {
	var bytes int64
	var files int
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().Before(cutoff) {
			bytes += info.Size()
			files++
		}
		return nil
	})
	return bytes, files
}
