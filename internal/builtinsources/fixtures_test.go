package builtinsources

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

type fixtureCase struct {
	Rank         string   `json:"rank"`
	List         string   `json:"list"`
	Detail       string   `json:"detail"`
	IDs          []string `json:"ids"`
	DetailTitle  string   `json:"detailTitle"`
	Playable     string   `json:"playable"`
	Mode         string   `json:"mode"`
	Referer      string   `json:"referer"`
	RefreshOn410 bool     `json:"refreshOn410"`
	Auth         bool     `json:"auth"`
}

type fixtureFile struct {
	Cases []fixtureCase `json:"cases"`
	// 兼容旧的单用例格式（顶层字段 + list.html/detail.html）。
	IDs          []string `json:"ids"`
	DetailTitle  string   `json:"detailTitle"`
	Playable     string   `json:"playable"`
	Mode         string   `json:"mode"`
	Referer      string   `json:"referer"`
	RefreshOn410 bool     `json:"refreshOn410"`
	Auth         bool     `json:"auth"`
}

func (f fixtureFile) cases() []fixtureCase {
	if len(f.Cases) > 0 {
		return f.Cases
	}
	return []fixtureCase{{
		IDs: f.IDs, DetailTitle: f.DetailTitle, Playable: f.Playable, Mode: f.Mode,
		Referer: f.Referer, RefreshOn410: f.RefreshOn410, Auth: f.Auth,
	}}
}

func readFixture(t *testing.T, id, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", id, name))
	if err != nil {
		t.Fatalf("读取 fixture %s/%s: %v", id, name, err)
	}
	return b
}

// TestBuiltinFixtures 用离线样本回放每个内置源：选择器/详情/下载地址任一失效都会失败。
// expect.json 可以写成 cases，覆盖一个源的多套版式（例如合并后的 qise 视频区/单视频）。
func TestBuiltinFixtures(t *testing.T) {
	ctx := context.Background()
	for _, pkg := range Packages() {
		pkg := pkg
		t.Run(pkg.ID, func(t *testing.T) {
			var file fixtureFile
			if err := json.Unmarshal(readFixture(t, pkg.ID, "expect.json"), &file); err != nil {
				t.Fatalf("解析 expect.json: %v", err)
			}
			for _, want := range file.cases() {
				want := want
				rank := want.Rank
				if rank == "" {
					rank = pkg.List.Ranks[0].Key
				}
				listName, detailName := want.List, want.Detail
				if listName == "" {
					listName = "list.html"
				}
				if detailName == "" {
					detailName = "detail.html"
				}
				t.Run(rank, func(t *testing.T) {
					f := &rule.FixtureFetcher{
						ListURL: pkg.ListURL(rank, 1),
						List:    readFixture(t, pkg.ID, listName),
						Detail:  readFixture(t, pkg.ID, detailName),
					}
					rs := rule.New(pkg, f)
					var rows []model.Row
					err := rs.Scrape(ctx, source.ScrapeRequest{
						Rank: rank, Pages: []int{1}, Limit: len(want.IDs) + 3, PageSize: 10,
					}, func(r model.Row) error {
						rows = append(rows, r)
						return nil
					})
					if err != nil {
						t.Fatalf("抓取失败: %v", err)
					}
					if len(rows) != len(want.IDs) {
						t.Fatalf("抓到 %d 条，期望 %d 条: %+v", len(rows), len(want.IDs), rows)
					}
					for i, row := range rows {
						if got, wantTok := row.Token, pkg.ID+"@"+want.IDs[i]; got != wantTok {
							t.Fatalf("第 %d 条 token=%q 期望 %q", i, got, wantTok)
						}
						if row.Title != want.DetailTitle {
							t.Fatalf("第 %d 条标题=%q 期望 %q", i, row.Title, want.DetailTitle)
						}
						if row.URL != want.Playable {
							t.Fatalf("第 %d 条播放地址=%q 期望 %q", i, row.URL, want.Playable)
						}
						if !strings.HasPrefix(row.CoverURL, "http") {
							t.Fatalf("第 %d 条封面不是绝对地址: %q", i, row.CoverURL)
						}
						if row.PageURL == "" {
							t.Fatalf("第 %d 条缺少页面地址", i)
						}
					}
					spec, err := rs.Resolve(ctx, rows[0])
					if err != nil {
						t.Fatalf("解析下载地址失败: %v", err)
					}
					if spec.Mode != want.Mode || spec.Engine != source.EngineNative {
						t.Fatalf("下载方式=%q 引擎=%q，期望 %q/native", spec.Mode, spec.Engine, want.Mode)
					}
					if spec.UseAuth != want.Auth {
						t.Fatalf("UseAuth=%v 期望 %v", spec.UseAuth, want.Auth)
					}
					if spec.RefreshOn410 != want.RefreshOn410 {
						t.Fatalf("RefreshOn410=%v 期望 %v", spec.RefreshOn410, want.RefreshOn410)
					}
					if want.Referer != "" {
						if got := spec.Headers["Referer"]; got != want.Referer {
							t.Fatalf("Referer=%q 期望 %q", got, want.Referer)
						}
					} else if len(spec.Headers) != 0 {
						t.Fatalf("该 CDN 不应带请求头: %+v", spec.Headers)
					}
				})
			}
		})
	}
}

// TestPektinoResolvePost 覆盖「X/Twitter 链接交给解析接口」的回放路径。
func TestPektinoPlayableSkipsPageContentURL(t *testing.T) {
	var pkg *rule.Package
	for _, p := range Packages() {
		if p.ID == "pektino" {
			pkg = p
			break
		}
	}
	if pkg == nil {
		t.Fatal("缺少 pektino 内置解析器")
	}
	f := &rule.FixtureFetcher{Detail: readFixture(t, "pektino", "detail-fallback.html")}
	row, err := rule.New(pkg, f).Detail(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if row.URL != "https://video.twimg.com/fallback/video.mp4?tag=29" {
		t.Fatalf("playable=%q，期望页面内 mp4", row.URL)
	}
}

func TestPektinoResolvePost(t *testing.T) {
	var pkg *rule.Package
	for _, p := range Packages() {
		if p.ID == "pektino" {
			pkg = p
		}
	}
	if pkg == nil {
		t.Fatal("缺少 pektino 内置解析器")
	}
	f := &rule.FixtureFetcher{PostResponse: []byte(`{"data":{"thumbnail":"https://pbs.twimg.com/x.jpg","url":"https://video.twimg.com/x.mp4","url_cd":"x"}}`)}
	rs := rule.New(pkg, f)
	row, err := rs.ScrapeURL(context.Background(), "https://x.com/demo/status/abc")
	if err != nil {
		t.Fatalf("解析 X 链接失败: %v", err)
	}
	if row.Token != "pektino@abc" {
		t.Fatalf("token=%q 期望 pektino@abc", row.Token)
	}
	if row.URL != "https://video.twimg.com/x.mp4" {
		t.Fatalf("播放地址=%q", row.URL)
	}
}

// TestMergedQiseLinkScrape 覆盖合并源对两种链接形态的链接抓取。
func TestMergedQiseLinkScrape(t *testing.T) {
	var pkg *rule.Package
	for _, p := range Packages() {
		if p.ID == "qise" {
			pkg = p
		}
	}
	if pkg == nil {
		t.Fatal("缺少 qise 内置解析器")
	}
	f := &rule.FixtureFetcher{
		ListURL: pkg.ListURL("latest-updates", 1),
		List:    readFixture(t, "qise", "list.html"),
		Detail:  readFixture(t, "qise", "detail.html"),
	}
	rs := rule.New(pkg, f)
	for _, raw := range []string{
		"https://rfdjzz.qise100.com/videos/view/401/",
		"https://rfdjzz.qise100.com/video/view/401",
	} {
		row, err := rs.ScrapeURL(context.Background(), raw)
		if err != nil {
			t.Fatalf("链接抓取 %s 失败: %v", raw, err)
		}
		if row.Token != "qise@401" || row.URL == "" {
			t.Fatalf("链接抓取 %s 结果不对: %+v", raw, row)
		}
	}
}
