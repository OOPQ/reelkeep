package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/proc"
	"github.com/OOPQ/reelkeep/internal/store"
)

type mediaStream struct {
	CodecType    string `json:"codec_type"`
	CodecName    string `json:"codec_name"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	AvgFrameRate string `json:"avg_frame_rate"`
	BitRate      string `json:"bit_rate"`
	Channels     int    `json:"channels"`
}

type mediaProbeJSON struct {
	Streams []mediaStream `json:"streams"`
	Format  struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
		BitRate    string `json:"bit_rate"`
	} `json:"format"`
}

type mediaInfo struct {
	Container     string  `json:"container"`
	VideoCodec    string  `json:"videoCodec"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	FPS           float64 `json:"fps"`
	Bitrate       int64   `json:"bitrate"`
	AudioCodec    string  `json:"audioCodec"`
	AudioChannels int     `json:"audioChannels"`
	AudioBitrate  int64   `json:"audioBitrate"`
	Duration      float64 `json:"duration"`
	FileSize      int64   `json:"fileSize"`
}

type transcodeEstimate struct {
	PresetCodec  string  `json:"presetCodec"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	VideoBitrate int64   `json:"videoBitrate"`
	AudioBitrate int64   `json:"audioBitrate"`
	CRF          int     `json:"crf"`
	Estimated    int64   `json:"estimatedSize"`
	SavedBytes   int64   `json:"savedBytes"`
	SavedPercent float64 `json:"savedPercent"`
	Quality      string  `json:"quality"`
	Available    bool    `json:"available"`
}

func probeMedia(ff, path string) (mediaInfo, bool) {
	var info mediaInfo
	fp := proc.FindFFprobe(ff)
	if fp == "" {
		return info, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, fp, "-v", "error", "-show_format", "-show_streams", "-of", "json", path)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return info, false
	}
	var raw mediaProbeJSON
	if json.Unmarshal(out, &raw) != nil {
		return info, false
	}
	info.Container = raw.Format.FormatName
	info.Duration, _ = strconv.ParseFloat(raw.Format.Duration, 64)
	info.Bitrate, _ = strconv.ParseInt(raw.Format.BitRate, 10, 64)
	for _, s := range raw.Streams {
		if s.CodecType == "video" && info.VideoCodec == "" {
			info.VideoCodec, info.Width, info.Height = s.CodecName, s.Width, s.Height
			parts := strings.Split(s.AvgFrameRate, "/")
			if len(parts) == 2 {
				n, _ := strconv.ParseFloat(parts[0], 64)
				d, _ := strconv.ParseFloat(parts[1], 64)
				if d > 0 {
					info.FPS = n / d
				}
			}
			info.Bitrate, _ = strconv.ParseInt(s.BitRate, 10, 64)
		}
		if s.CodecType == "audio" && info.AudioCodec == "" {
			info.AudioCodec, info.AudioChannels = s.CodecName, s.Channels
			info.AudioBitrate, _ = strconv.ParseInt(s.BitRate, 10, 64)
		}
	}
	if st, err := os.Stat(path); err == nil {
		info.FileSize = st.Size()
	}
	return info, info.VideoCodec != ""
}

func estimateTranscode(info mediaInfo, preset string) transcodeEstimate {
	e := transcodeEstimate{Available: info.Duration > 0, AudioBitrate: info.AudioBitrate}
	if e.AudioBitrate <= 0 {
		e.AudioBitrate = 128000
	}
	switch preset {
	case "remux":
		e.PresetCodec, e.Width, e.Height = info.VideoCodec, info.Width, info.Height
		e.VideoBitrate, e.Estimated = info.Bitrate, info.FileSize
		e.Quality = "不改变画质"
	case "standard1080":
		e.PresetCodec, e.Width, e.Height, e.CRF = "h264", 1920, 1080, 23
		e.VideoBitrate = 4_500_000
		e.Quality = "接近原画"
	case "hevc720":
		e.PresetCodec, e.Width, e.Height, e.CRF = "hevc", 1280, 720, 28
		e.VideoBitrate = 1_300_000
		e.Quality = "体积更小，旧设备可能不支持"
	default:
		e.PresetCodec, e.Width, e.Height, e.CRF = "h264", 1280, 720, 26
		e.VideoBitrate = 2_000_000
		e.Quality = "轻微损失"
	}
	if preset != "remux" {
		// Do not predict a result larger than the source. Low-bitrate sources
		// often cannot be improved by a higher-bitrate preset.
		if info.Bitrate > 0 {
			maxVideo := int64(float64(info.Bitrate) * 0.85)
			if e.VideoBitrate > maxVideo {
				e.VideoBitrate = maxVideo
			}
		}
		e.Estimated = int64(float64(e.VideoBitrate+e.AudioBitrate) * info.Duration / 8)
		if e.Estimated >= info.FileSize && info.FileSize > 0 {
			e.Estimated = int64(float64(info.FileSize) * 0.97)
		}
	}
	e.SavedBytes = info.FileSize - e.Estimated
	if info.FileSize > 0 && e.SavedBytes > 0 {
		e.SavedPercent = float64(e.SavedBytes) / float64(info.FileSize) * 100
	}
	if preset != "remux" && e.SavedBytes <= 0 {
		e.Quality = "源文件码率较低，压缩收益很小"
	}
	return e
}

func (s *Server) probeRow(row model.Row) (store.MediaProbe, mediaInfo, bool) {
	uid := s.coverUID(row)
	if p, ok, _ := s.st.MediaProbe(uid); ok {
		info := mediaInfo{Container: p.Container, VideoCodec: p.VideoCodec, Width: p.Width,
			Height: p.Height, FPS: p.FPS, Bitrate: p.Bitrate, AudioCodec: p.AudioCodec,
			AudioChannels: p.AudioChannels, AudioBitrate: p.AudioBitrate, Duration: p.Duration,
			FileSize: p.FileSize}
		if st, err := os.Stat(row.FilePath); err == nil && st.Size() == p.FileSize {
			return p, info, true
		}
	}
	info, ok := probeMedia(s.ffmpegPath(), row.FilePath)
	if !ok {
		return store.MediaProbe{}, info, false
	}
	p := store.MediaProbe{UID: uid, Token: row.Token, Container: info.Container,
		VideoCodec: info.VideoCodec, Width: info.Width, Height: info.Height, FPS: info.FPS,
		Bitrate: info.Bitrate, AudioCodec: info.AudioCodec, AudioChannels: info.AudioChannels,
		AudioBitrate: info.AudioBitrate, Duration: info.Duration, FileSize: info.FileSize,
		ProbedAt: time.Now().Format("2006-01-02 15:04:05")}
	_ = s.st.SaveMediaProbe(p)
	return p, info, true
}

func (s *Server) handleTranscodeCandidateDetail(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	row, ok, err := s.st.GetRow(token)
	if err != nil || !ok {
		bad(w, "条目不存在")
		return
	}
	p, info, ok := s.probeRow(row)
	if !ok {
		bad(w, "无法读取媒体信息")
		return
	}
	estimates := map[string]transcodeEstimate{}
	for _, preset := range transcodePresets {
		estimates[preset.ID] = estimateTranscode(info, preset.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": token, "probe": p, "estimates": estimates})
}

func (s *Server) handleTranscodeEstimateBatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tokens []string `json:"tokens"`
		Preset string   `json:"preset"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.Tokens) == 0 {
		bad(w, "没有选择视频")
		return
	}
	if len(body.Tokens) > 100 {
		bad(w, "一次最多 100 条")
		return
	}
	var current, estimated, saved int64
	unknown := 0
	items := []map[string]any{}
	for _, token := range body.Tokens {
		row, ok, err := s.st.GetRow(token)
		if err != nil || !ok {
			unknown++
			continue
		}
		_, info, ok := s.probeRow(row)
		if !ok {
			unknown++
			continue
		}
		e := estimateTranscode(info, body.Preset)
		current += info.FileSize
		estimated += e.Estimated
		saved += e.SavedBytes
		items = append(items, map[string]any{"token": token, "currentSize": info.FileSize, "estimatedSize": e.Estimated, "savedBytes": e.SavedBytes})
	}
	if current > 0 && estimated > current {
		estimated = current
	}
	if saved < 0 {
		saved = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "count": len(items), "unknown": unknown,
		"currentSize": current, "estimatedSize": estimated, "savedBytes": saved,
		"items": items,
	})
}

func (s *Server) handleTranscodeEstimate(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	preset := strings.TrimSpace(r.URL.Query().Get("preset"))
	row, ok, err := s.st.GetRow(token)
	if err != nil || !ok {
		bad(w, "条目不存在")
		return
	}
	_, info, ok := s.probeRow(row)
	if !ok {
		bad(w, "无法读取媒体信息")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "estimate": estimateTranscode(info, preset)})
}

// handleMaintenanceProbeMedia 分批补全本地视频的时长和分辨率。
// 只处理已有文件但 seconds/res 缺失的 done 条目；每次最多 50 条，避免一次卡住请求。
func (s *Server) handleMaintenanceProbeMedia(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Limit int `json:"limit"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	limit := body.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	available := proc.FindFFprobe(s.ffmpegPath()) != ""

	s.mu.RLock()
	rows := append([]model.Row(nil), s.rows...)
	s.mu.RUnlock()

	var candidates []model.Row
	for _, row := range rows {
		if row.Status != "done" || row.FilePath == "" || !fileExists(row.FilePath) {
			continue
		}
		if strings.TrimSpace(row.Seconds) != "" && strings.TrimSpace(row.Res) != "" && strings.TrimSpace(row.Duration) != "" {
			continue
		}
		candidates = append(candidates, row)
	}

	updated, failed := 0, 0
	remaining := 0
	if available {
		for i, row := range candidates {
			if i >= limit {
				remaining++
				continue
			}
			if s.fillMediaInfo(row.Token) {
				updated++
			} else {
				failed++
			}
		}
	}

	if updated > 0 {
		s.invalidateStorageOverview()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "available": available, "updated": updated, "failed": failed,
		"remaining": remaining, "candidates": len(candidates),
	})
}

// fillMediaInfos 串行补齐一批条目的时长和分辨率，避免导入大量文件时同时拉起大量 ffprobe。
func (s *Server) fillMediaInfos(tokens []string) {
	for _, token := range tokens {
		s.fillMediaInfo(token)
	}
}

// fillMediaInfo 在下载完成/本地导入后补全一条条目的媒体元数据。
func (s *Server) fillMediaInfo(token string) bool {
	row, ok, err := s.st.GetRow(token)
	if err != nil || !ok || row.Status != "done" || row.FilePath == "" || !fileExists(row.FilePath) {
		return false
	}
	if strings.TrimSpace(row.Seconds) != "" && strings.TrimSpace(row.Res) != "" && strings.TrimSpace(row.Duration) != "" {
		return false
	}
	_, info, ok := s.probeRow(row)
	if !ok || info.Width <= 0 || info.Height <= 0 || info.Duration <= 0 {
		return false
	}
	next := row
	next.Res = fmt.Sprintf("%dx%d", info.Width, info.Height)
	next.Seconds = strconv.FormatFloat(info.Duration, 'f', 2, 64)
	next.Duration = formatClock(info.Duration)
	if err := s.st.UpsertRows([]model.Row{next}); err != nil {
		return false
	}
	s.mu.Lock()
	for i := range s.rows {
		if s.rows[i].Token == next.Token {
			s.rows[i].Res = next.Res
			s.rows[i].Seconds = next.Seconds
			s.rows[i].Duration = next.Duration
			break
		}
	}
	s.mu.Unlock()
	s.Bump(true)
	s.invalidateStorageOverview()
	return true
}
