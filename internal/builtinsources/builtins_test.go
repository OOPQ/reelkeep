package builtinsources

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/rule"
)

func TestPackagesValidate(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Packages() {
		if p == nil {
			t.Fatal("nil package")
		}
		if seen[p.ID] {
			t.Fatalf("duplicate id %s", p.ID)
		}
		seen[p.ID] = true
		if len(p.List.Ranks) == 0 {
			t.Fatalf("%s has no ranks", p.ID)
		}
		if errs := p.Validate(); len(errs) > 0 {
			t.Fatalf("%s invalid: %v", p.ID, errs)
		}
	}
	if len(seen) != len(IDs()) {
		t.Fatalf("IDs count = %d, packages = %d", len(IDs()), len(seen))
	}
	for _, id := range IDs() {
		if !seen[id] {
			t.Fatalf("IDs contains unknown package %s", id)
		}
	}
}

// TestQiseMergedRanks 确认同站两个旧源合并后榜单不重名、两种下载方式都声明了。
func TestQiseMergedRanks(t *testing.T) {
	var pkg *rule.Package
	for _, p := range Packages() {
		if p.ID == "qise" {
			pkg = p
		}
	}
	if pkg == nil {
		t.Fatal("缺少 qise")
	}
	seen := map[string]bool{}
	for _, r := range pkg.List.Ranks {
		if seen[r.Key] {
			t.Fatalf("重复榜单 key: %s", r.Key)
		}
		seen[r.Key] = true
	}
	if !seen["video-all"] || !seen["latest-updates"] {
		t.Fatalf("合并后的榜单缺失: %v", seen)
	}
	if len(pkg.List.Ranks) != 39 {
		t.Fatalf("合并后榜单数 = %d，期望 39", len(pkg.List.Ranks))
	}
	modes := pkg.Manifest().DownloadModes
	if len(modes) != 2 || modes[0] != "http" || modes[1] != "hls" {
		t.Fatalf("DownloadModes = %v，期望 [http hls]", modes)
	}
	for _, id := range IDs() {
		if id == "qise-video" {
			t.Fatal("qise-video 应已合并进 qise")
		}
	}
}
