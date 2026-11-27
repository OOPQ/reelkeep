package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OOPQ/reelkeep/internal/dedupe"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/proc"
)

type healthIssue struct {
	Token      string `json:"token"`
	Title      string `json:"title"`
	Source     string `json:"source"`
	FilePath   string `json:"filePath"`
	FileName   string `json:"fileName"`
	Issue      string `json:"issue"` // missing | unreadable | zero | extension | size_mismatch | unplayable
	Detail     string `json:"detail"`
	DBSize     int64  `json:"dbSize"`
	ActualSize int64  `json:"actualSize"`
}

type healthOrphan struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Date string `json:"date"`
}

type healthReport struct {
	ScannedAt string         `json:"scannedAt"`
	Deep      bool           `json:"deep"`
	Checked   int            `json:"checked"`
	Issues    []healthIssue  `json:"issues"`
	Orphans   []healthOrphan `json:"orphans"`
	Warnings  []string       `json:"warnings"`
}

var healthVideoExts = map[string]bool{
	".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".wmv": true,
	".flv": true, ".webm": true, ".m4v": true, ".ts": true, ".m2ts": true,
	".mpg": true, ".mpeg": true, ".rmvb": true, ".rm": true, ".3gp": true,
	".ogv": true, ".asf": true, ".vob": true,
}

func probeVideo(ctx context.Context, bin, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=codec_type",
		"-of", "csv=p=0", path)
	proc.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	if strings.TrimSpace(string(out)) == "" {
		return fmt.Errorf("没有视频流")
	}
	return nil
}

func (s *Server) handleHealthScan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Deep    bool `json:"deep"`
		Czkawka bool `json:"czkawka"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	s.mu.RLock()
	rows := make([]model.Row, 0, len(s.rows))
	known := make(map[string]bool, len(s.rows))
	byPath := make(map[string]model.Row, len(s.rows))
	for _, row := range s.rows {
		if strings.TrimSpace(row.FilePath) != "" {
			key := normalizeDedupePath(row.FilePath)
			known[key] = true
			byPath[key] = row
		}
		if row.Status != "recycled" && strings.TrimSpace(row.FilePath) != "" {
			rows = append(rows, row)
		}
	}
	contentDir := s.paths.Content
	s.mu.RUnlock()

	report := healthReport{ScannedAt: time.Now().Format("2006-01-02 15:04:05"), Deep: body.Deep, Issues: []healthIssue{}, Orphans: []healthOrphan{}}
	for _, f := range walkMP4(contentDir, 4) {
		if known[normalizeDedupePath(f)] {
			continue
		}
		st, err := os.Stat(f)
		if err != nil || st.IsDir() || st.Size() == 0 {
			continue
		}
		report.Orphans = append(report.Orphans, healthOrphan{
			Path: f, Name: filepath.Base(f), Size: st.Size(),
			Date: st.ModTime().Format("2006-01-02 15:04:05"),
		})
	}
	var probeCandidates []model.Row
	for _, row := range rows {
		report.Checked++
		st, err := os.Stat(row.FilePath)
		if err != nil {
			issue := healthIssue{Token: row.Token, Title: row.Title, Source: row.Source, FilePath: row.FilePath, FileName: row.FileName, DBSize: parseSize(row.FileSize)}
			if os.IsNotExist(err) {
				issue.Issue, issue.Detail = "missing", "文件不存在"
			} else {
				issue.Issue, issue.Detail = "unreadable", err.Error()
			}
			report.Issues = append(report.Issues, issue)
			continue
		}
		if st.IsDir() {
			report.Issues = append(report.Issues, healthIssue{Token: row.Token, Title: row.Title, Source: row.Source, FilePath: row.FilePath, FileName: row.FileName, Issue: "unreadable", Detail: "路径是目录，不是视频文件"})
			continue
		}
		dbSize := parseSize(row.FileSize)
		issue := healthIssue{Token: row.Token, Title: row.Title, Source: row.Source, FilePath: row.FilePath, FileName: row.FileName, DBSize: dbSize, ActualSize: st.Size()}
		if st.Size() == 0 {
			issue.Issue, issue.Detail = "zero", "文件大小为 0"
			report.Issues = append(report.Issues, issue)
			continue
		}
		ext := strings.ToLower(filepath.Ext(row.FilePath))
		if !healthVideoExts[ext] {
			issue.Issue, issue.Detail = "extension", "扩展名不是常见视频格式"
			if ext != "" {
				issue.Detail += "：" + ext
			}
			report.Issues = append(report.Issues, issue)
			continue
		}
		if dbSize > 0 && dbSize != st.Size() {
			issue.Issue, issue.Detail = "size_mismatch", fmt.Sprintf("台账 %d 字节，实际 %d 字节", dbSize, st.Size())
			report.Issues = append(report.Issues, issue)
			continue
		}
		if body.Deep {
			probeCandidates = append(probeCandidates, row)
		}
	}

	if body.Deep {
		bin := s.ffprobePath()
		if bin == "" {
			report.Warnings = append(report.Warnings, "未找到 ffprobe，已跳过可播放性检测；安装完整 FFmpeg 后可深度检测")
		} else {
			ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
			defer cancel()
			var mu sync.Mutex
			var wg sync.WaitGroup
			sem := make(chan struct{}, 4)
			timeout := false
			for i, row := range probeCandidates {
				if ctx.Err() != nil {
					timeout = true
					break
				}
				wg.Add(1)
				go func(i int, row model.Row) {
					defer wg.Done()
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-ctx.Done():
						return
					}
					if err := probeVideo(ctx, bin, row.FilePath); err != nil {
						mu.Lock()
						report.Issues = append(report.Issues, healthIssue{
							Token: row.Token, Title: row.Title, Source: row.Source,
							FilePath: row.FilePath, FileName: row.FileName,
							Issue: "unplayable", Detail: "无法解析视频流：" + err.Error(),
							DBSize: parseSize(row.FileSize), ActualSize: fileSize(row.FilePath),
						})
						mu.Unlock()
					}
				}(i, row)
			}
			wg.Wait()
			if timeout || ctx.Err() != nil {
				report.Warnings = append(report.Warnings, "深度检测超过 60 秒，部分文件未检测完；可再次运行继续")
			}
		}
	}
	if body.Czkawka {
		s.cfgMu.Lock()
		czkawkaPath := strings.TrimSpace(s.settings.CzkawkaPath)
		s.cfgMu.Unlock()
		cli, _, err := dedupe.Detect(czkawkaPath)
		if err != nil {
			report.Warnings = append(report.Warnings, "Czkawka 不可用，已跳过损坏/扩展名检查："+err.Error())
		} else {
			ffprobe := s.ffprobePath()
			ffmpegDir := ""
			if ffprobe != "" {
				ffmpegDir = filepath.Dir(ffprobe)
			}
			runner := dedupe.Runner{Path: cli, FFmpegDir: ffmpegDir, Threads: 2, WorkDir: filepath.Join(s.paths.DataDir, "dedupe")}
			ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
			defer cancel()
			if ext, err := runner.BadExtensions(ctx, contentDir); err != nil {
				report.Warnings = append(report.Warnings, "Czkawka 扩展名检查失败："+err.Error())
			} else {
				for _, e := range ext {
					row, ok := byPath[normalizeDedupePath(e.Path)]
					if !ok {
						continue
					}
					report.Issues = append(report.Issues, healthIssue{
						Token: row.Token, Title: row.Title, Source: row.Source, FilePath: row.FilePath,
						FileName: row.FileName, Issue: "bad_extension", ActualSize: e.Size,
						Detail: fmt.Sprintf("扩展名 .%s，实际内容更像 .%s", e.CurrentExt, e.ProperExt),
					})
				}
			}
			if ffprobe == "" {
				report.Warnings = append(report.Warnings, "缺少 ffprobe，已跳过 Czkawka 损坏文件检查")
			} else if broken, err := runner.Broken(ctx, contentDir); err != nil {
				report.Warnings = append(report.Warnings, "Czkawka 损坏文件检查失败："+err.Error())
			} else {
				for _, b := range broken {
					row, ok := byPath[normalizeDedupePath(b.Path)]
					if !ok {
						continue
					}
					detail := "文件损坏"
					if b.Error != "" {
						detail += "：" + b.Error
					}
					report.Issues = append(report.Issues, healthIssue{
						Token: row.Token, Title: row.Title, Source: row.Source, FilePath: row.FilePath,
						FileName: row.FileName, Issue: "broken", ActualSize: b.Size, Detail: detail,
					})
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "report": report})
}

func parseSize(v string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
}

func fileSize(path string) int64 {
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		return st.Size()
	}
	return 0
}

func (s *Server) handleHealthRefresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		bad(w, "invalid json")
		return
	}
	if len(body.Tokens) == 0 {
		bad(w, "tokens 为空")
		return
	}
	if len(body.Tokens) > 200 {
		body.Tokens = body.Tokens[:200]
	}
	s.mu.RLock()
	rows := make([]model.Row, len(s.rows))
	copy(rows, s.rows)
	s.mu.RUnlock()

	refreshed := 0
	var errs []string
	for _, token := range body.Tokens {
		row, ok := findRow(rows, token)
		if !ok || row.FilePath == "" {
			errs = append(errs, token+": 没有文件路径")
			continue
		}
		st, err := os.Stat(row.FilePath)
		if err != nil || st.IsDir() {
			errs = append(errs, token+": 文件不存在或不可读")
			continue
		}
		if err := s.st.UpdateFileStat(token, strconv.FormatInt(st.Size(), 10), st.ModTime().Format("2006-01-02 15:04:05")); err != nil {
			errs = append(errs, token+": "+err.Error())
			continue
		}
		s.mu.Lock()
		for i := range s.rows {
			if s.rows[i].Token == token {
				s.rows[i].FileSize = strconv.FormatInt(st.Size(), 10)
				s.rows[i].FileDate = st.ModTime().Format("2006-01-02 15:04:05")
				break
			}
		}
		s.mu.Unlock()
		refreshed++
	}
	if refreshed > 0 {
		s.Bump(true)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "refreshed": refreshed, "errors": errs})
}
