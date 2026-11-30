package rule

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/extractor"
	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// NativeSource 把一个独立 extractor 进程适配成现有的 Source 能力接口。
type NativeSource struct {
	pkg  *Package
	host *extractor.Host
}

func NewNativeSource(p *Package, host *extractor.Host) *NativeSource {
	return &NativeSource{pkg: p, host: host}
}

func (s *NativeSource) ID() string             { return s.pkg.ID }
func (s *NativeSource) Provider() string       { return s.pkg.ID }
func (s *NativeSource) Capabilities() []string { return s.pkg.Capabilities }

func (s *NativeSource) HealthCheck(ctx context.Context) error {
	_, err := s.host.Handshake(ctx)
	return err
}

func (s *NativeSource) Scrape(ctx context.Context, req source.ScrapeRequest, emit func(model.Row) error) error {
	rank := req.Rank
	if rank == "" {
		rank = s.pkg.firstRank()
	}
	pages := req.Pages
	if len(pages) == 0 {
		pages = []int{1}
	}
	limit := req.Limit
	if limit < 0 {
		limit = 0
	}
	emitted := 0
	for _, page := range pages {
		pageLimit := req.PageSize
		if pageLimit <= 0 {
			pageLimit = s.pkg.List.PageSize
		}
		var res extractor.ListResult
		if err := s.host.Call(ctx, "list", extractor.ListParams{
			Rank: rank, Page: page, Limit: pageLimit, BaseURL: s.pkg.BaseURL,
		}, &res); err != nil {
			return fmt.Errorf("extractor list: %w", err)
		}
		for _, er := range res.Rows {
			if req.Skip > 0 {
				req.Skip--
				continue
			}
			if limit > 0 && emitted >= limit {
				return nil
			}
			row := s.rowFromExtractor(er, rank, page)
			if err := emit(row); err != nil {
				return err
			}
			emitted++
			if req.Progress != nil {
				req.Progress("details", emitted, limit)
			}
		}
	}
	return nil
}

func (s *NativeSource) List(ctx context.Context, req source.ListRequest) ([]source.ItemRef, error) {
	rank := req.Rank
	if rank == "" {
		rank = s.pkg.firstRank()
	}
	pages := req.Pages
	if len(pages) == 0 {
		pages = []int{1}
	}
	limit := req.Limit
	if limit < 0 {
		limit = 0
	}
	var out []source.ItemRef
	for _, page := range pages {
		pageLimit := req.PageSize
		if pageLimit <= 0 {
			pageLimit = s.pkg.List.PageSize
		}
		var res extractor.ListResult
		if err := s.host.Call(ctx, "list", extractor.ListParams{
			Rank: rank, Page: page, Limit: pageLimit, BaseURL: s.pkg.BaseURL,
		}, &res); err != nil {
			return nil, err
		}
		for _, er := range res.Rows {
			if req.Skip > 0 {
				req.Skip--
				continue
			}
			if limit > 0 && len(out) >= limit {
				return out, nil
			}
			if strings.TrimSpace(er.ID) == "" || strings.TrimSpace(er.PageURL) == "" {
				continue
			}
			out = append(out, source.ItemRef{
				Provider: s.pkg.ID, NativeID: er.ID, PageURL: er.PageURL,
				TitleHint: er.Title, CoverURL: er.Cover, Rank: rank, Page: page,
			})
		}
	}
	return out, nil
}

func (s *NativeSource) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	var res extractor.URLResult
	if err := s.host.Call(ctx, "url", extractor.URLParams{URL: rawURL}, &res); err != nil {
		return model.Row{}, fmt.Errorf("extractor url: %w", err)
	}
	return s.rowFromExtractor(res.Row, "", 0), nil
}

func (s *NativeSource) ScrapePlaylist(ctx context.Context, rawURL string) ([]model.Row, string, error) {
	var res extractor.PlaylistResult
	if err := s.host.Call(ctx, "playlist", extractor.PlaylistParams{URL: rawURL}, &res); err != nil {
		return nil, "", fmt.Errorf("extractor playlist: %w", err)
	}
	rows := make([]model.Row, 0, len(res.Rows))
	for _, er := range res.Rows {
		rows = append(rows, s.rowFromExtractor(er, "", 0))
	}
	return rows, res.Name, nil
}

func (s *NativeSource) Detail(ctx context.Context, id string) (model.Row, error) {
	var res extractor.DetailResult
	if err := s.host.Call(ctx, "detail", extractor.DetailParams{ID: id}, &res); err != nil {
		return model.Row{}, err
	}
	return s.rowFromExtractor(res.Row, "", 0), nil
}

func (s *NativeSource) Cover(ctx context.Context, r model.Row) (string, error) {
	if r.CoverURL != "" {
		return r.CoverURL, nil
	}
	row, err := s.Detail(ctx, r.SourceID)
	if err != nil {
		return "", err
	}
	return row.CoverURL, nil
}

func (s *NativeSource) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	var res extractor.ResolveResult
	if err := s.host.Call(ctx, "resolve", extractor.ResolveParams{
		ID: r.SourceID, Row: s.rowToExtractor(r),
	}, &res); err != nil {
		return source.DownloadSpec{}, err
	}
	return source.DownloadSpec{
		URL: res.URL, Mode: res.Mode, Headers: res.Headers,
		RefreshOn410: res.RefreshOn410, UseAuth: res.UseAuth,
	}, nil
}

func (s *NativeSource) Refresh(ctx context.Context, r model.Row) (model.Row, error) {
	return s.Detail(ctx, r.SourceID)
}

func (s *NativeSource) rowFromExtractor(er extractor.Row, rank string, page int) model.Row {
	provider := s.pkg.ID
	native := strings.TrimSpace(er.ID)
	if native == "" {
		native = model.MediaUID(provider, er.PageURL, "")
	}
	token := identity.Token(provider, native)
	headers, _ := json.Marshal(er.Headers)
	extra, _ := json.Marshal(er.Extra)
	pageStr := ""
	if page > 0 {
		pageStr = strconv.Itoa(page)
	}
	kind := strings.TrimSpace(er.DownloadMode)
	if kind == "" {
		kind = "http"
	}
	row := model.Row{
		Token: token, UID: identity.UID(provider, native), Status: "new",
		Engine: "native", Origin: "imported", Source: provider, SourceID: native,
		Title: er.Title, PageURL: er.PageURL, URL: er.Playable,
		CoverURL: er.Cover, Duration: er.Duration, Seconds: er.Seconds,
		DownloadKind: kind, DownloadHeaders: string(headers),
		Rank: rank, Page: pageStr, Extra: string(extra),
	}
	return row
}

func (s *NativeSource) rowToExtractor(r model.Row) extractor.Row {
	var headers map[string]string
	_ = json.Unmarshal([]byte(r.DownloadHeaders), &headers)
	var extra map[string]any
	_ = json.Unmarshal([]byte(r.Extra), &extra)
	return extractor.Row{
		ID: r.SourceID, Title: r.Title, PageURL: r.PageURL, Cover: r.CoverURL,
		Duration: r.Duration, Seconds: r.Seconds, Playable: r.URL,
		DownloadMode: r.DownloadKind, Headers: headers, Extra: extra,
	}
}

// 编译期确认能力接口。
var (
	_ source.Source           = (*NativeSource)(nil)
	_ source.ListSource       = (*NativeSource)(nil)
	_ source.Detailer         = (*NativeSource)(nil)
	_ source.Coverer          = (*NativeSource)(nil)
	_ source.URLScraper       = (*NativeSource)(nil)
	_ source.PlaylistScraper  = (*NativeSource)(nil)
	_ source.DownloadResolver = (*NativeSource)(nil)
	_ source.Refresher        = (*NativeSource)(nil)
)
