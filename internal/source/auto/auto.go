// Package auto 是通用链接兜底源：热门站整条交给 yt-dlp，其余站点先试 yt-dlp 再回退网页解析。
package auto

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/source/web"
	ytsrc "github.com/OOPQ/reelkeep/internal/source/ytdlp"
	yt "github.com/OOPQ/reelkeep/internal/ytdlp"
)

// handoff 控制「热门站整条交给 yt-dlp」。默认开启；设置页可关闭作为逃生开关。
var handoff atomic.Bool

func init() { handoff.Store(true) }

// ConfigureHandoff 更新热门站直通开关（来自应用设置）。
func ConfigureHandoff(enabled bool) { handoff.Store(enabled) }

// HandoffEnabled 返回当前开关状态。
func HandoffEnabled() bool { return handoff.Load() }

// ytdlpEngine 是 auto 需要的 yt-dlp 能力；抽成接口方便测试注入。
type ytdlpEngine interface {
	Available() bool
	ScrapeURL(ctx context.Context, rawURL string) (model.Row, error)
	Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error)
}

type webEngine interface {
	ScrapeURL(ctx context.Context, rawURL string) (model.Row, error)
	Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error)
}

// Source 实现 source.Source + URLScraper + DownloadResolver。
type Source struct {
	y ytdlpEngine
	w webEngine
}

// New 创建通用兜底源。
func New(y *ytsrc.Adapter) *Source {
	w, _ := web.New().(webEngine)
	if w == nil {
		w = &web.Adapter{}
	}
	var eng ytdlpEngine
	if y != nil {
		eng = y
	}
	return &Source{y: eng, w: w}
}

// ID 返回通用兜底源的标识。
func (s *Source) ID() string { return "other" }

// Capabilities 返回能力。
func (s *Source) Capabilities() []string { return []string{"scrape", "download"} }

// Scrape 通用源不支持榜单。
func (s *Source) Scrape(ctx context.Context, req source.ScrapeRequest, emit func(model.Row) error) error {
	return errors.New("通用源只支持粘贴链接")
}

// HealthCheck 无固定站点。
func (s *Source) HealthCheck(ctx context.Context) error { return nil }

// ScrapeURL 解析一个链接：热门站只走 yt-dlp，其余站点先 yt-dlp 再回退网页解析。
func (s *Source) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	if site, known := ytsrc.KnownSite(rawURL); known && HandoffEnabled() {
		if s.y == nil || !s.y.Available() {
			return model.Row{}, fmt.Errorf("%s 链接需要 yt-dlp 解析，但本机还没有安装：请到「设置 → yt-dlp」里下载或填写路径", site)
		}
		row, err := s.y.ScrapeURL(ctx, rawURL)
		if err != nil {
			// OpenLoad/PhantomJS 分支已被 yt-dlp 移除。热门站通常不网页兜底，
			// 但这一类错误继续交给 yt-dlp 只会得到同一个死路，改试 web 的浏览器解析。
			if yt.IsLegacyOpenLoad(err.Error()) && s.w != nil {
				if fallback, werr := s.w.ScrapeURL(ctx, rawURL); werr == nil {
					return fallback, nil
				}
			}
			// 热门站不回退网页解析：通用解析挑出来的多半是广告或错误流。
			return model.Row{}, fmt.Errorf("yt-dlp: %w", err)
		}
		// 整条交给 yt-dlp 下载（含音视频合并），不再由我们挑直链。
		if page := firstNonEmpty(row.PageURL, row.URL); page != "" {
			row.URL = page
		}
		row.DownloadKind = "ytdlp"
		row.DownloadHeaders = ""
		return row, nil
	}

	var yerr error
	if s.y != nil && s.y.Available() {
		row, err := s.y.ScrapeURL(ctx, rawURL)
		if err == nil {
			return row, nil
		}
		yerr = err
	}
	row, err := s.w.ScrapeURL(ctx, rawURL)
	if err != nil {
		if yerr != nil {
			return model.Row{}, fmt.Errorf("yt-dlp: %v；网页解析: %w", yerr, err)
		}
		return model.Row{}, err
	}
	return row, nil
}

// Resolve 按行的实际来源分派。
func (s *Source) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	// 热门站/Provider 行虽然 source 变成 youtube/bilibili，下载仍走 yt-dlp。
	if (strings.EqualFold(r.Source, "ytdlp") || strings.EqualFold(r.DownloadKind, "ytdlp")) && s.y != nil {
		return s.y.Resolve(ctx, r)
	}
	return s.w.Resolve(ctx, r)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
