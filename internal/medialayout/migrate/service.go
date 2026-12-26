package migrate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/download"
	"github.com/OOPQ/reelkeep/internal/medialayout"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

// Options 是布局迁移服务依赖的外部能力。
type Options struct {
	ContentDir    string
	DataDir       string
	Store         *store.Store
	Rows          func() []model.Row
	HasDownloader bool
	Log           func(area, msg string)
	Reload        func()
}

// Service 负责布局计划、迁移日志的读写与执行、撤销。
type Service struct {
	opt Options
}

func New(opt Options) *Service { return &Service{opt: opt} }

func (s *Service) log(area, msg string) {
	if s.opt.Log != nil {
		s.opt.Log(area, msg)
	}
}

func (s *Service) reload() {
	if s.opt.Reload != nil {
		s.opt.Reload()
	}
}

// JournalPath 返回迁移日志文件路径。
func (s *Service) JournalPath() string {
	return filepath.Join(s.opt.DataDir, JournalName)
}

// LoadJournal 读取迁移日志；不存在时返回 nil, nil。
func (s *Service) LoadJournal() (*Journal, error) {
	b, err := os.ReadFile(s.JournalPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var j Journal
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, fmt.Errorf("读取布局迁移日志失败: %w", err)
	}
	return &j, nil
}

// SaveJournal 原子写入迁移日志（先写临时文件再重命名）。
func (s *Service) SaveJournal(j *Journal) error {
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	p := s.JournalPath()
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

// Report 组装当前布局状态；blockReason 由调用方（api）给出。
func (s *Service) Report(blockReason string) Report {
	rep := Report{Plan: s.BuildPlan()}
	if j, _ := s.LoadJournal(); j != nil {
		rep.Migration = j
		rep.MigrationActive = j.State == "running" || j.State == "failed"
	}
	if blockReason != "" {
		rep.Blocked, rep.BlockReason = true, blockReason
	}
	return rep
}

// BuildPlan 按当前台账、磁盘与下载任务计算布局计划（不写任何东西）。
func (s *Service) BuildPlan() Plan {
	var rows []model.Row
	if s.opt.Rows != nil {
		rows = s.opt.Rows()
	}
	content := s.opt.ContentDir
	plan := Plan{GeneratedAt: time.Now().Format("2006-01-02 15:04:05"), Items: []Change{}, Parts: []Change{}}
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
			if strings.EqualFold(base, medialayout.FileName(rows[i].Source, base)) && filepath.Dir(filepath.Clean(p)) == filepath.Clean(content) {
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
				if cand := filepath.Join(content, base); fileExists(cand) {
					oldPath = cand
				} else if cand := filepath.Join(content, medialayout.Source(row.Source), base); fileExists(cand) {
					oldPath = cand
				}
			}
		}
		if oldPath == "" || !pathUnderRoot(content, oldPath) {
			plan.Missing++
			plan.Items = append(plan.Items, Change{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, Action: "missing", Reason: "条目没有指向媒体目录内的文件"})
			continue
		}
		if medialayout.IsWorkPath(content, oldPath) {
			plan.Missing++
			plan.Items = append(plan.Items, Change{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, Action: "missing", Reason: "条目指向下载工作区"})
			continue
		}
		st, err := os.Stat(oldPath)
		if err != nil || st.IsDir() {
			plan.Missing++
			plan.Items = append(plan.Items, Change{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, Action: "missing", Reason: "文件不存在"})
			continue
		}
		display := filepath.Base(oldPath)
		desired := medialayout.FileName(row.Source, display)
		target := filepath.Join(content, desired)
		action := "move"
		if strings.EqualFold(filepath.Clean(target), filepath.Clean(oldPath)) {
			action = "already"
			plan.AlreadyFlat++
			used[normPath(target)] = true
			plan.Items = append(plan.Items, Change{Token: row.Token, Title: row.Title, Source: row.Source, OldPath: oldPath, NewPath: target, Action: "already", Size: st.Size(), Mtime: st.ModTime().Format("2006-01-02 15:04:05")})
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
				if !fileExists(filepath.Join(content, candidate)) && !used[normPath(filepath.Join(content, candidate))] {
					break
				}
				candidate = fmt.Sprintf("%s-%d.mp4", baseStem, n)
			}
			target = filepath.Join(content, candidate)
			plan.Renamed++
			action = "renamed"
		}
		used[normPath(target)] = true
		plan.ToMove++
		plan.Items = append(plan.Items, Change{
			Token: row.Token, Title: row.Title, Source: row.Source,
			OldPath: oldPath, NewPath: target, Action: action,
			Size: st.Size(), Mtime: st.ModTime().Format("2006-01-02 15:04:05"),
		})
	}

	// 可续传的下载工作文件（.part 及分片状态）从旧落点搬到 .work/<uid>.mp4.part。
	if s.opt.HasDownloader && s.opt.Store != nil {
		if tasks, err := s.opt.Store.LoadTasks(); err == nil {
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
				_, oldPart := oldDownloadPaths(content, t)
				_, newPart := medialayout.WorkPath(content, uid)
				if normPath(oldPart) == normPath(newPart) {
					continue
				}
				for _, p := range []struct{ old, new string }{{oldPart, newPart}, {oldPart + ".json", newPart + ".json"}} {
					if !fileExists(p.old) {
						continue
					}
					newPath := p.new
					if fileExists(newPath) {
						plan.Parts = append(plan.Parts, Change{Token: t.Token, Title: t.Name, OldPath: p.old, NewPath: newPath, Action: "conflict", Reason: "新工作区已有同名文件，未覆盖"})
						continue
					}
					plan.PartFiles++
					plan.Parts = append(plan.Parts, Change{Token: t.Token, Title: t.Name, OldPath: p.old, NewPath: newPath, Action: "task"})
				}
			}
		}
	}
	return plan
}

// JournalFromPlan 把计划转成待执行的迁移日志。
func JournalFromPlan(plan Plan, backupName string) *Journal {
	now := time.Now().Format("2006-01-02 15:04:05")
	j := &Journal{
		Version: 1, ID: fmt.Sprintf("layout-%d", time.Now().UnixNano()), State: "running",
		StartedAt: now, Backup: backupName,
	}
	for _, it := range plan.Items {
		switch it.Action {
		case "move", "renamed":
			j.Items = append(j.Items, Item{
				Token: it.Token, Source: it.Source, OldPath: it.OldPath, NewPath: it.NewPath,
				Size: it.Size, Mtime: it.Mtime, State: "pending",
			})
		}
	}
	for _, it := range plan.Parts {
		j.Parts = append(j.Parts, Part{
			Token: it.Token, OldPath: it.OldPath, NewPath: it.NewPath, State: "pending",
		})
	}
	return j
}

func iifPath(p string) string { return strings.TrimSpace(p) }

func taskUIDOf(t model.DownloadTask) string {
	if strings.TrimSpace(t.UID) != "" {
		return strings.TrimSpace(t.UID)
	}
	return model.MediaUID(t.Source, t.SourceID, t.Token)
}

// oldDownloadPaths 复刻升级前的下载落点，只用于找出可续传的旧 .part 工作文件。
func oldDownloadPaths(content string, t model.DownloadTask) (final, part string) {
	return download.LegacyPaths(content, t)
}
