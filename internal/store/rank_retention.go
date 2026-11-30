package store

import (
	"fmt"
	"strings"
	"time"
)

// SnapshotRetention controls how much immutable chart history is kept.
// The latest snapshots are always kept; daily/weekly anchors preserve trend data.
type SnapshotRetention struct {
	KeepLatest     int
	KeepFailedDays int
	KeepDailyDays  int
	KeepWeeklyDays int
}

var DefaultSnapshotRetention = SnapshotRetention{
	KeepLatest:     100,
	KeepFailedDays: 30,
	KeepDailyDays:  90,
	KeepWeeklyDays: 365,
}

func (p SnapshotRetention) normalized() SnapshotRetention {
	if p.KeepLatest <= 0 {
		p.KeepLatest = DefaultSnapshotRetention.KeepLatest
	}
	if p.KeepFailedDays <= 0 {
		p.KeepFailedDays = DefaultSnapshotRetention.KeepFailedDays
	}
	if p.KeepDailyDays <= 0 {
		p.KeepDailyDays = DefaultSnapshotRetention.KeepDailyDays
	}
	if p.KeepWeeklyDays <= 0 {
		p.KeepWeeklyDays = DefaultSnapshotRetention.KeepWeeklyDays
	}
	return p
}

type snapshotAge struct {
	id         int64
	capturedAt string
	status     string
}

// PruneRankSnapshots removes old snapshots for one chart while preserving:
//   - latest N snapshots;
//   - recent failed snapshots;
//   - one snapshot per day for the daily window;
//   - one snapshot per ISO week for the weekly window.
func (s *Store) PruneRankSnapshots(chartID string, policy SnapshotRetention) (int, error) {
	chartID = strings.TrimSpace(chartID)
	if chartID == "" {
		return 0, nil
	}
	policy = policy.normalized()
	rows, err := s.db.Query(`SELECT id,captured_at,status FROM rank_snapshots
		WHERE chart_id=? ORDER BY id DESC`, chartID)
	if err != nil {
		return 0, err
	}
	var list []snapshotAge
	for rows.Next() {
		var item snapshotAge
		if err := rows.Scan(&item.id, &item.capturedAt, &item.status); err != nil {
			_ = rows.Close()
			return 0, err
		}
		list = append(list, item)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if len(list) == 0 {
		return 0, nil
	}

	now := time.Now()
	failedCutoff := now.AddDate(0, 0, -policy.KeepFailedDays)
	dailyCutoff := now.AddDate(0, 0, -policy.KeepDailyDays)
	weeklyCutoff := now.AddDate(0, 0, -policy.KeepWeeklyDays)
	keep := make(map[int64]bool, len(list))
	daily := make(map[string]bool)
	weekly := make(map[string]bool)

	for i, item := range list {
		if i < policy.KeepLatest {
			keep[item.id] = true
			continue
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", item.capturedAt, time.Local)
		if err != nil {
			keep[item.id] = true
			continue
		}
		if item.status == "failed" && t.After(failedCutoff) {
			keep[item.id] = true
			continue
		}
		if t.After(dailyCutoff) {
			day := t.Format("2006-01-02")
			if !daily[day] {
				daily[day] = true
				keep[item.id] = true
				continue
			}
		}
		if t.After(weeklyCutoff) {
			year, week := t.ISOWeek()
			key := fmt.Sprintf("%04d-%02d", year, week)
			if !weekly[key] {
				weekly[key] = true
				keep[item.id] = true
			}
		}
	}

	var remove []int64
	for _, item := range list {
		if !keep[item.id] {
			remove = append(remove, item.id)
		}
	}
	if len(remove) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	const chunkSize = 400
	for start := 0; start < len(remove); start += chunkSize {
		end := start + chunkSize
		if end > len(remove) {
			end = len(remove)
		}
		chunk := remove[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if _, err := tx.Exec(`DELETE FROM rank_entries WHERE snapshot_id IN (`+placeholders+`)`, args...); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM rank_snapshots WHERE id IN (`+placeholders+`)`, args...); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(remove), nil
}

// PruneAllRankSnapshots applies the default retention policy to every chart.
func (s *Store) PruneAllRankSnapshots(policy SnapshotRetention) (int, error) {
	rows, err := s.db.Query(`SELECT DISTINCT chart_id FROM rank_snapshots`)
	if err != nil {
		return 0, err
	}
	var charts []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return 0, err
		}
		charts = append(charts, id)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	total := 0
	for _, id := range charts {
		n, err := s.PruneRankSnapshots(id, policy)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
