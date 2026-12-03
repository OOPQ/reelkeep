package auto

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
	"github.com/OOPQ/reelkeep/internal/source/web"
)

type fakeYt struct {
	row   model.Row
	err   error
	calls int
}

func (f *fakeYt) Available() bool { return true }

func (f *fakeYt) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	f.calls++
	if f.err != nil {
		return model.Row{}, f.err
	}
	return f.row, nil
}

func (f *fakeYt) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	return source.DownloadSpec{URL: r.URL, Mode: r.DownloadKind}, nil
}

type fakeWeb struct {
	row   model.Row
	err   error
	calls int
}

func (f *fakeWeb) ScrapeURL(ctx context.Context, rawURL string) (model.Row, error) {
	f.calls++
	if f.err != nil {
		return model.Row{}, f.err
	}
	return f.row, nil
}

func (f *fakeWeb) Resolve(ctx context.Context, r model.Row) (source.DownloadSpec, error) {
	return source.DownloadSpec{URL: r.URL, Mode: r.DownloadKind}, nil
}

func newWithFake(f *fakeYt) *Source {
	return &Source{y: f, w: &web.Adapter{}}
}

func TestKnownSiteWithoutYtdlpFails(t *testing.T) {
	ConfigureHandoff(true)
	defer ConfigureHandoff(true)
	s := &Source{}
	_, err := s.ScrapeURL(context.Background(), "https://www.youtube.com/watch?v=abc")
	if err == nil || !strings.Contains(err.Error(), "yt-dlp") {
		t.Fatalf("热门站缺 yt-dlp 时应直接提示安装: %v", err)
	}
}

func TestKnownSiteHandsOffToYtdlp(t *testing.T) {
	ConfigureHandoff(true)
	defer ConfigureHandoff(true)
	f := &fakeYt{row: model.Row{
		Token: "ytdlp@abc", Source: "ytdlp", SourceID: "abc",
		Title: "测试", PageURL: "https://www.youtube.com/watch?v=abc",
		URL: "https://cdn.example.com/v.mp4", DownloadKind: "http",
		DownloadHeaders: `{"Referer":"https://www.youtube.com/"}`,
	}}
	row, err := newWithFake(f).ScrapeURL(context.Background(), "https://www.youtube.com/watch?v=abc")
	if err != nil {
		t.Fatalf("热门站应走 yt-dlp: %v", err)
	}
	if row.DownloadKind != "ytdlp" || row.URL != f.row.PageURL {
		t.Fatalf("热门站应整条交给 yt-dlp（URL=页面, kind=ytdlp）: %+v", row)
	}
	if row.DownloadHeaders != "" {
		t.Fatalf("由 yt-dlp 下载时不应保留直链 headers: %q", row.DownloadHeaders)
	}
}

func TestKnownSiteYtdlpErrorDoesNotFallBack(t *testing.T) {
	ConfigureHandoff(true)
	defer ConfigureHandoff(true)
	f := &fakeYt{err: errors.New("HTTP Error 412")}
	w := &fakeWeb{}
	s := &Source{y: f, w: w}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := s.ScrapeURL(ctx, "https://www.youtube.com/watch?v=abc")
	if err == nil || !strings.Contains(err.Error(), "yt-dlp:") {
		t.Fatalf("热门站失败应直接返回 yt-dlp 的错误: %v", err)
	}
	if strings.Contains(err.Error(), "网页解析") {
		t.Fatalf("热门站失败不应回退网页解析: %v", err)
	}
	if f.calls != 1 || w.calls != 0 {
		t.Fatalf("yt-dlp 应只被调用一次、web 不应被调用: yt=%d web=%d", f.calls, w.calls)
	}
}

func TestKnownSiteLegacyYtdlpFallsBackToWeb(t *testing.T) {
	ConfigureHandoff(true)
	defer ConfigureHandoff(true)
	f := &fakeYt{err: errors.New("ERROR: PhantomJS not found, Please download it from https://phantomjs.org/download.html")}
	w := &fakeWeb{row: model.Row{
		Token: "web@fallback", Source: "web", URL: "https://cdn.example.com/v.mp4", DownloadKind: "http",
	}}
	s := &Source{y: f, w: w}
	row, err := s.ScrapeURL(context.Background(), "https://www.youtube.com/watch?v=abc")
	if err != nil {
		t.Fatalf("OpenLoad/PhantomJS 错误应自动回退 web: %v", err)
	}
	if row.URL != "https://cdn.example.com/v.mp4" || w.calls != 1 {
		t.Fatalf("回退结果不对: row=%+v webCalls=%d", row, w.calls)
	}
}

func TestUnknownDirectLinkUsesWeb(t *testing.T) {
	ConfigureHandoff(true)
	defer ConfigureHandoff(true)
	s := New(nil)
	row, err := s.ScrapeURL(context.Background(), "https://cdn.example.com/path/a.m3u8")
	if err != nil {
		t.Fatalf("未知站的直链应走网页解析: %v", err)
	}
	if row.URL != "https://cdn.example.com/path/a.m3u8" || row.DownloadKind != "hls" {
		t.Fatalf("直链结果不对: %+v", row)
	}
}

func TestHandoffToggle(t *testing.T) {
	defer ConfigureHandoff(true)
	ConfigureHandoff(false)
	if HandoffEnabled() {
		t.Fatal("关闭后 HandoffEnabled 应为 false")
	}
	ConfigureHandoff(true)
	if !HandoffEnabled() {
		t.Fatal("开启后 HandoffEnabled 应为 true")
	}
}
