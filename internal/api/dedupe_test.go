package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/dedupe"
	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/store"
)

func testBucket(tokens ...string) *tokenBucket {
	b := &tokenBucket{tokens: map[string]bool{}, kinds: map[dedupe.Kind]bool{}, entries: map[string]dedupe.Entry{}}
	for _, token := range tokens {
		b.tokens[token] = true
	}
	return b
}

func TestMergeTokenBucketsKeepsWeakOverlapSeparate(t *testing.T) {
	a := testBucket("a", "b")
	b := testBucket("a", "b", "c")
	c := testBucket("a", "d")
	groups := mergeTokenBuckets([]*tokenBucket{a, b, c})
	if len(groups) != 2 {
		t.Fatalf("期望 2 组（ab 与 abc 合并，ad 单独），实际 %d", len(groups))
	}
	var merged bool
	for _, g := range groups {
		if len(g.tokens) == 3 {
			merged = true
		}
	}
	if !merged {
		t.Fatalf("ab 与 abc 应合并: %+v", groups)
	}
}

func TestMakeDedupeGroupSuggestsHigherResolution(t *testing.T) {
	rows := map[string]*model.Row{
		"a": {Token: "a", Title: "A", Rating: "5"},
		"b": {Token: "b", Title: "B", Rating: "1"},
	}
	w720, h720 := 1280, 720
	w1080, h1080 := 1920, 1080
	b := testBucket("a", "b")
	b.kinds[dedupe.KindVideo] = true
	b.entries["a"] = dedupe.Entry{Size: 100, Width: &w720, Height: &h720}
	b.entries["b"] = dedupe.Entry{Size: 90, Width: &w1080, Height: &h1080}
	g := (&Server{}).makeDedupeGroup(b, rows)
	if g.SuggestedToken != "b" || g.Confidence != "high" {
		t.Fatalf("建议/置信度不对: %+v", g)
	}
	if !g.Items[0].Suggested {
		t.Fatalf("建议项应排在第一位: %+v", g.Items)
	}
}

func TestApplyDedupeKeepPolicyAndProtected(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "keep")
	items := []dedupeItem{
		{Row: model.Row{Token: "a", FilePath: filepath.Join(keep, "a.mp4"), FileAddedAt: "2026-01-01 00:00:00", Rating: "5"}, Size: 100, Width: 10, Height: 10},
		{Row: model.Row{Token: "b", FilePath: filepath.Join(t.TempDir(), "b.mp4"), FileAddedAt: "2026-02-01 00:00:00", Rating: "1"}, Size: 200, Width: 20, Height: 20},
	}
	groups := []dedupeGroup{{Items: items}}
	applyDedupePolicy(groups, "largest", []string{keep})
	if groups[0].SuggestedToken != "b" || groups[0].Items[1].Protected || !groups[0].Items[0].Protected {
		t.Fatalf("最大文件策略/保护标记不对: %+v", groups[0])
	}
	applyDedupePolicy(groups, "newest", nil)
	if groups[0].SuggestedToken != "b" {
		t.Fatalf("最新入库应优先 b: %+v", groups[0])
	}
	applyDedupePolicy(groups, "oldest", nil)
	if groups[0].SuggestedToken != "a" {
		t.Fatalf("最早入库应优先 a: %+v", groups[0])
	}
}

func TestVisibleDedupeGroupsFiltersRecycledAndIgnored(t *testing.T) {
	s := &Server{
		rows: []model.Row{
			{Token: "a", Status: "done"},
			{Token: "b", Status: "done"},
			{Token: "c", Status: "recycled"},
		},
		dedupeIgnores: map[string]bool{},
	}
	g := dedupeGroup{
		Signature: "sig",
		Items: []dedupeItem{
			{Row: model.Row{Token: "a"}},
			{Row: model.Row{Token: "b"}},
			{Row: model.Row{Token: "c"}},
		},
	}
	report := &dedupeReport{Groups: []dedupeGroup{g}}
	out, stats := s.visibleDedupeGroups(report.Groups, "", nil, false)
	if len(out) != 1 || len(out[0].Items) != 2 || stats.Items != 2 {
		t.Fatalf("回收站条目应被过滤: %+v %+v", out, stats)
	}
	s.dedupeIgnores["sig"] = true
	out, _ = s.visibleDedupeGroups(report.Groups, "", nil, false)
	if len(out) != 0 {
		t.Fatalf("忽略签名应过滤整组: %+v", out)
	}
}

func TestCoverCandidatesIncludeNativeName(t *testing.T) {
	paths := coverCandidates(`C:\cache\covers`, "pektino@abc", "abc")
	if len(paths) != 2 {
		t.Fatalf("应生成完整 token 和原生 id 两个封面路径: %v", paths)
	}
	if !strings.HasSuffix(paths[0], "pektino@abc.jpg") || !strings.HasSuffix(paths[1], "abc.jpg") {
		t.Fatalf("封面候选路径不对: %v", paths)
	}
}

func TestDedupeIgnoreEndpoints(t *testing.T) {
	fs := &fakeURLSource{token: "fake@1", newURL: ""}
	_, st, ts := newP2Server(t, fs, nil)
	if err := st.SaveDedupeIgnore("sig-1", `["a","b"]`); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(ts.URL + "/api/dedupe/ignored")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Items []store.DedupeIgnore `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&list)
	_ = resp.Body.Close()
	if len(list.Items) != 1 || list.Items[0].Signature != "sig-1" {
		t.Fatalf("忽略列表不对: %+v", list)
	}
	body, _ := json.Marshal(map[string]any{"signature": "sig-1"})
	resp, err = http.Post(ts.URL+"/api/dedupe/unignore", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	ok, err := st.LoadDedupeIgnores()
	if err != nil || ok["sig-1"] {
		t.Fatalf("恢复忽略失败: %v %+v", err, ok)
	}
}

func TestProtectedTokens(t *testing.T) {
	dir := t.TempDir()
	s := &Server{
		rows: []model.Row{
			{Token: "a", FilePath: filepath.Join(dir, "keep", "a.mp4")},
			{Token: "b", FilePath: filepath.Join(t.TempDir(), "b.mp4")},
		},
		settings: config.Settings{DedupeProtectedDirs: []string{filepath.Join(dir, "keep")}},
	}
	got := s.protectedTokens([]string{"a", "b"})
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("保护目录删除拦截不对: %v", got)
	}
}

func TestMakeDedupeGroupMarksPossibleSubclip(t *testing.T) {
	rows := map[string]*model.Row{
		"a": {Token: "a"},
		"b": {Token: "b"},
	}
	b := testBucket("a", "b")
	b.kinds[dedupe.KindVideo] = true
	b.entries["a"] = dedupe.Entry{Duration: 100}
	b.entries["b"] = dedupe.Entry{Duration: 40}
	g := (&Server{}).makeDedupeGroup(b, rows)
	found := false
	for _, reason := range g.Reasons {
		if reason == "可能片段包含" {
			found = true
		}
	}
	if !found {
		t.Fatalf("时长差很大时应提示可能片段包含: %+v", g.Reasons)
	}
}

func TestDedupeSignatureStable(t *testing.T) {
	a := dedupeSignature([]string{"b", "a"})
	b := dedupeSignature([]string{"a", "b"})
	if a != b || a == "" {
		t.Fatalf("签名应不受顺序影响: %q %q", a, b)
	}
}
