package source

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

// 下载引擎：native 走内置 HTTP/HLS 下载器；ytdlp 把页面地址重新交给 yt-dlp。
const (
	EngineNative = "native"
	EngineYTDLP  = "ytdlp"
)

// 传输方式。ModeYTDLP 是兼容旧 wire 值的伪模式，等价于 Engine=ytdlp。
const (
	ModeHTTP  = "http"
	ModeHLS   = "hls"
	ModeYTDLP = "ytdlp"
)

// yt-dlp 画质上限；实际选择由引擎按站点可用格式降级。
const (
	QualityBest = "best"
	Quality2160 = "2160"
	Quality1440 = "1440"
	Quality1080 = "1080"
	Quality720  = "720"
	Quality480  = "480"
)

var qualitySet = map[string]bool{
	QualityBest: true,
	Quality2160: true,
	Quality1440: true,
	Quality1080: true,
	Quality720:  true,
	Quality480:  true,
}

// ValidQuality 判断画质枚举是否合法（空串表示跟随设置，也视为合法）。
func ValidQuality(q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return q == "" || qualitySet[q]
}

// NormalizeQuality 归一化画质；非法值返回空串，由调用方决定报错还是用默认值。
func NormalizeQuality(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" || q == "auto" {
		return QualityBest
	}
	if qualitySet[q] {
		return q
	}
	return ""
}

// NormalizeMode 归一化传输方式；未知值回退 http。
func NormalizeMode(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case ModeHLS:
		return ModeHLS
	case ModeYTDLP:
		return ModeYTDLP
	default:
		return ModeHTTP
	}
}

// NormalizeEngine 归一化引擎名；空/auto 表示交给调用方决定。
func NormalizeEngine(e string) string {
	switch strings.ToLower(strings.TrimSpace(e)) {
	case EngineNative:
		return EngineNative
	case EngineYTDLP:
		return EngineYTDLP
	default:
		return ""
	}
}

// EngineForMode 推导引擎：ytdlp 模式固定 ytdlp，其余为 native。
func EngineForMode(mode string) string {
	if NormalizeMode(mode) == ModeYTDLP {
		return EngineYTDLP
	}
	return EngineNative
}

// ResolveDownload 是下载地址解析的唯一入口：优先源实现的 DownloadResolver，
// 再用 manifest 的 authType 补 UseAuth，最后按 row 的字段兜底。
func (r *Registry) ResolveDownload(ctx context.Context, row model.Row) (DownloadSpec, error) {
	spec := DownloadSpec{
		URL:     strings.TrimSpace(row.URL),
		Mode:    NormalizeMode(row.DownloadKind),
		PageURL: strings.TrimSpace(row.PageURL),
		Headers: map[string]string{},
	}
	if row.DownloadHeaders != "" {
		_ = json.Unmarshal([]byte(row.DownloadHeaders), &spec.Headers)
		if spec.Headers == nil {
			spec.Headers = map[string]string{}
		}
	}

	src, ok := r.Get(row.Source)
	if !ok && strings.EqualFold(row.DownloadKind, ModeYTDLP) {
		// Provider 行（youtube@...）的 source 是 provider 名，下载器注册的是 ytdlp。
		src, ok = r.Get("ytdlp")
	}
	if ok {
		if dr, ok := src.(DownloadResolver); ok {
			got, err := dr.Resolve(ctx, row)
			if err != nil {
				return spec, err
			}
			spec = got
			if spec.Headers == nil {
				spec.Headers = map[string]string{}
			}
			if spec.Mode == "" {
				spec.Mode = NormalizeMode(row.DownloadKind)
			}
			if spec.PageURL == "" {
				spec.PageURL = strings.TrimSpace(row.PageURL)
			}
		}
	}
	if m, ok := r.Manifest(row.Source); ok && m.AuthType != "" {
		spec.UseAuth = true
	}
	if spec.Engine == "" {
		if NormalizeMode(spec.Mode) == ModeYTDLP || strings.EqualFold(row.DownloadKind, ModeYTDLP) {
			spec.Engine = EngineYTDLP
		} else {
			spec.Engine = EngineNative
		}
	}
	if strings.TrimSpace(spec.URL) == "" && row.URL != "" {
		spec.URL = strings.TrimSpace(row.URL)
	}
	return spec, nil
}

// ScrapeOne 是单条链接抓取的唯一入口：源声明了 playlist 且支持时批量抓，
// 否则按单条详情抓取。
func ScrapeOne(ctx context.Context, src Source, rawURL string) (rows []model.Row, playlist string, err error) {
	us, ok := src.(URLScraper)
	if !ok {
		id := ""
		if src != nil {
			id = src.ID()
		}
		return nil, "", fmt.Errorf("源 %s 不支持链接抓取", id)
	}
	if SupportsPlaylist(src) {
		return src.(PlaylistScraper).ScrapePlaylist(ctx, rawURL)
	}
	row, err := us.ScrapeURL(ctx, rawURL)
	if err != nil {
		return nil, "", err
	}
	return []model.Row{row}, "", nil
}

// SupportsPlaylist 判断抓取器是否真的写了 playlist 段（声明式实现）。
func SupportsPlaylist(v any) bool {
	ps, ok := v.(PlaylistScraper)
	if !ok {
		return false
	}
	if sup, ok := ps.(PlaylistSupporter); ok {
		return sup.SupportsPlaylist()
	}
	return true
}
