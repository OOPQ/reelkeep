package store

import (
	"strings"
	"time"
)

// MediaJob 是转码/压缩任务的持久状态。文件交换是否完成必须以这条记录为准，
// 不能靠缓存目录里是否存在备份来猜。
type MediaJob struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Token       string  `json:"token"`
	UID         string  `json:"uid"`
	State       string  `json:"state"`
	Preset      string  `json:"preset"`
	InputPath   string  `json:"inputPath"`
	StagingPath string  `json:"stagingPath"`
	BackupPath  string  `json:"backupPath"`
	OutputPath  string  `json:"outputPath"`
	OldSize     int64   `json:"oldSize"`
	NewSize     int64   `json:"newSize"`
	OldMtime    string  `json:"oldMtime"`
	NewMtime    string  `json:"newMtime"`
	Progress    float64 `json:"progress"`
	Speed       string  `json:"speed"`
	Error       string  `json:"error"`
	CreatedAt   string  `json:"createdAt"`
	StartedAt   string  `json:"startedAt"`
	SwappedAt   string  `json:"swappedAt"`
	FinishedAt  string  `json:"finishedAt"`
}

func (s *Store) SaveMediaJob(j MediaJob) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	if j.CreatedAt == "" {
		j.CreatedAt = now
	}
	_, err := s.db.Exec(`INSERT INTO media_jobs
		(id, kind, token, uid, state, preset, input_path, staging_path, backup_path, output_path,
		 old_size, new_size, old_mtime, new_mtime, progress, speed, error,
		 created_at, started_at, swapped_at, finished_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
		  state=excluded.state, preset=excluded.preset, input_path=excluded.input_path,
		  staging_path=excluded.staging_path, backup_path=excluded.backup_path,
		  output_path=excluded.output_path, old_size=excluded.old_size, new_size=excluded.new_size,
		  old_mtime=excluded.old_mtime, new_mtime=excluded.new_mtime, progress=excluded.progress,
		  speed=excluded.speed, error=excluded.error, started_at=excluded.started_at,
		  swapped_at=excluded.swapped_at, finished_at=excluded.finished_at`,
		j.ID, j.Kind, j.Token, j.UID, j.State, j.Preset, j.InputPath, j.StagingPath,
		j.BackupPath, j.OutputPath, j.OldSize, j.NewSize, j.OldMtime, j.NewMtime,
		j.Progress, j.Speed, j.Error, j.CreatedAt, j.StartedAt, j.SwappedAt, j.FinishedAt)
	return err
}

func (s *Store) UpdateMediaJob(j MediaJob) error {
	_, err := s.db.Exec(`UPDATE media_jobs SET state=?, staging_path=?, backup_path=?, output_path=?,
		old_size=?, new_size=?, old_mtime=?, new_mtime=?, progress=?, speed=?, error=?,
		started_at=?, swapped_at=?, finished_at=? WHERE id=?`,
		j.State, j.StagingPath, j.BackupPath, j.OutputPath, j.OldSize, j.NewSize,
		j.OldMtime, j.NewMtime, j.Progress, j.Speed, j.Error,
		j.StartedAt, j.SwappedAt, j.FinishedAt, j.ID)
	return err
}

func (s *Store) MediaJob(id string) (MediaJob, bool, error) {
	var j MediaJob
	err := s.db.QueryRow(`SELECT COALESCE(id,''), COALESCE(kind,''), COALESCE(token,''), COALESCE(uid,''),
		COALESCE(state,''), COALESCE(preset,''), COALESCE(input_path,''), COALESCE(staging_path,''),
		COALESCE(backup_path,''), COALESCE(output_path,''), COALESCE(old_size,0), COALESCE(new_size,0),
		COALESCE(old_mtime,''), COALESCE(new_mtime,''), COALESCE(progress,0), COALESCE(speed,''),
		COALESCE(error,''), COALESCE(created_at,''), COALESCE(started_at,''), COALESCE(swapped_at,''),
		COALESCE(finished_at,'') FROM media_jobs WHERE id=?`, id).Scan(
		&j.ID, &j.Kind, &j.Token, &j.UID, &j.State, &j.Preset, &j.InputPath, &j.StagingPath,
		&j.BackupPath, &j.OutputPath, &j.OldSize, &j.NewSize, &j.OldMtime, &j.NewMtime,
		&j.Progress, &j.Speed, &j.Error, &j.CreatedAt, &j.StartedAt, &j.SwappedAt, &j.FinishedAt)
	if err != nil {
		return j, false, nil
	}
	return j, true, nil
}

type MediaJobSummary struct {
	Jobs       int
	SavedBytes int64
	BackupJobs int
}

// MediaJobSummary 是存储治理概览用的聚合，不返回逐条任务。
func (s *Store) MediaJobSummary() (MediaJobSummary, error) {
	var out MediaJobSummary
	err := s.db.QueryRow(`SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN state='done' AND old_size > new_size THEN old_size-new_size ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN state='done' AND COALESCE(backup_path,'') <> '' THEN 1 ELSE 0 END), 0)
		FROM media_jobs`).Scan(&out.Jobs, &out.SavedBytes, &out.BackupJobs)
	return out, err
}

func (s *Store) ListMediaJobs(limit int) ([]MediaJob, error) {
	if limit <= 0 {
		limit = 50
	}
	return s.queryMediaJobs(`SELECT id, kind, token, uid, state, preset, input_path, staging_path,
		backup_path, output_path, old_size, new_size, old_mtime, new_mtime, progress, speed, error,
		created_at, started_at, swapped_at, finished_at FROM media_jobs
		ORDER BY created_at DESC, id LIMIT ?`, limit)
}

func (s *Store) NonTerminalMediaJobs() ([]MediaJob, error) {
	return s.queryMediaJobs(`SELECT id, kind, token, uid, state, preset, input_path, staging_path,
		backup_path, output_path, old_size, new_size, old_mtime, new_mtime, progress, speed, error,
		created_at, started_at, swapped_at, finished_at FROM media_jobs
		WHERE state IN ('queued','running','validating','swapping')`)
}

func (s *Store) ListMediaJobsFiltered(state, preset, q, sortBy, dir string, offset, limit int) ([]MediaJob, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	where := []string{"1=1"}
	args := []any{}
	if state == "active" {
		where = append(where, "state IN ('queued','running','validating','swapping')")
	} else if state != "" {
		where = append(where, "state=?")
		args = append(args, state)
	}
	if preset != "" {
		where = append(where, "preset=?")
		args = append(args, preset)
	}
	if strings.TrimSpace(q) != "" {
		where = append(where, "(token LIKE ? OR id LIKE ? OR output_path LIKE ?)")
		like := "%" + strings.TrimSpace(q) + "%"
		args = append(args, like, like, like)
	}
	order := "created_at DESC, id DESC"
	switch sortBy {
	case "finished":
		order = "finished_at DESC, id DESC"
	case "saved":
		order = "(old_size-new_size) DESC, id DESC"
	}
	if strings.EqualFold(dir, "asc") {
		order = strings.ReplaceAll(order, "DESC", "ASC")
	}
	base := " FROM media_jobs WHERE " + strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRow("SELECT COUNT(*)"+base, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	jobs, err := s.queryMediaJobs(`SELECT id, kind, token, uid, state, preset, input_path, staging_path,
		backup_path, output_path, old_size, new_size, old_mtime, new_mtime, progress, speed, error,
		created_at, started_at, swapped_at, finished_at`+base+
		" ORDER BY "+order+" LIMIT ? OFFSET ?", args...)
	return jobs, total, err
}

func (s *Store) ActiveMediaJobTokens() (map[string]MediaJob, error) {
	jobs, err := s.NonTerminalMediaJobs()
	if err != nil {
		return nil, err
	}
	out := make(map[string]MediaJob, len(jobs))
	for _, j := range jobs {
		out[j.Token] = j
	}
	return out, nil
}

func (s *Store) LatestDoneMediaJobs() (map[string]MediaJob, error) {
	jobs, err := s.ListMediaJobs(1000)
	if err != nil {
		return nil, err
	}
	out := map[string]MediaJob{}
	for _, j := range jobs {
		if j.State != "done" && j.State != "rolled_back" {
			continue
		}
		if _, ok := out[j.Token]; !ok {
			out[j.Token] = j
		}
	}
	return out, nil
}

func (s *Store) ActiveMediaJobForToken(token string) (MediaJob, bool, error) {
	var j MediaJob
	err := s.db.QueryRow(`SELECT id, kind, token, uid, state, preset, input_path, staging_path,
		backup_path, output_path, old_size, new_size, old_mtime, new_mtime, progress, speed, error,
		created_at, started_at, swapped_at, finished_at FROM media_jobs
		WHERE token=? AND state IN ('queued','running','validating','swapping') LIMIT 1`, token).Scan(
		&j.ID, &j.Kind, &j.Token, &j.UID, &j.State, &j.Preset, &j.InputPath, &j.StagingPath,
		&j.BackupPath, &j.OutputPath, &j.OldSize, &j.NewSize, &j.OldMtime, &j.NewMtime,
		&j.Progress, &j.Speed, &j.Error, &j.CreatedAt, &j.StartedAt, &j.SwappedAt, &j.FinishedAt)
	if err != nil {
		return j, false, nil
	}
	return j, true, nil
}

func (s *Store) queryMediaJobs(query string, args ...any) ([]MediaJob, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaJob
	for rows.Next() {
		var j MediaJob
		if err := rows.Scan(&j.ID, &j.Kind, &j.Token, &j.UID, &j.State, &j.Preset,
			&j.InputPath, &j.StagingPath, &j.BackupPath, &j.OutputPath,
			&j.OldSize, &j.NewSize, &j.OldMtime, &j.NewMtime,
			&j.Progress, &j.Speed, &j.Error, &j.CreatedAt, &j.StartedAt,
			&j.SwappedAt, &j.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
