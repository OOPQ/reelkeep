package rule

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/source"
)

func testPackage(t *testing.T, name string) *Package {
	t.Helper()
	p, err := Parse(readFile(t, name))
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return p
}

func TestManagerLoadsBuiltins(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "source-state.json")
	reg := source.EmptyRegistry()
	m := NewManager(statePath, reg)
	if err := m.SetBuiltins([]*Package{testPackage(t, "demo.json")}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	list := m.List()
	if len(list) != 1 || list[0].Origin != "builtin" || !list[0].Enabled {
		t.Fatalf("内置源列表不对: %+v", list)
	}
	if _, ok := reg.Get("demo"); !ok {
		t.Fatal("内置源应注册到 Registry")
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.json")); !os.IsNotExist(err) {
		t.Fatalf("内置源不应写入用户目录: %v", err)
	}
}

func TestManagerStatePersists(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "source-state.json")
	pkg := testPackage(t, "demo.json")

	m := NewManager(statePath, source.EmptyRegistry())
	if err := m.SetBuiltins([]*Package{pkg}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	if err := m.SetEnabled("demo", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.reg.Get("demo"); ok {
		t.Fatal("禁用后不应还在注册表")
	}

	m2 := NewManager(statePath, source.EmptyRegistry())
	if err := m2.SetBuiltins([]*Package{pkg}); err != nil {
		t.Fatal(err)
	}
	if errs := m2.LoadAll(); len(errs) != 0 {
		t.Fatalf("reload: %v", errs)
	}
	list := m2.List()
	if len(list) != 1 || list[0].Enabled {
		t.Fatalf("禁用状态没持久化: %+v", list)
	}
}

func TestManagerMigratesLegacyState(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "source-state.json")
	legacyDir := filepath.Join(dir, "sources")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"items":[{"id":"demo","enabled":false,"lastError":"legacy boom"}]}`
	if err := os.WriteFile(filepath.Join(legacyDir, "sources.index.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewManager(statePath, source.EmptyRegistry())
	if err := m.SetBuiltins([]*Package{testPackage(t, "demo.json")}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	list := m.List()
	if len(list) != 1 || list[0].Enabled || list[0].LastError != "legacy boom" {
		t.Fatalf("旧状态未迁移: %+v", list)
	}
	if err := m.SetEnabled("demo", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("新状态文件未写入: %v", err)
	}
}

func TestManagerRecordResult(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(filepath.Join(dir, "source-state.json"), source.EmptyRegistry())
	if err := m.SetBuiltins([]*Package{testPackage(t, "demo.json")}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	m.RecordResult("demo", errors.New("boom"))
	list := m.List()
	if list[0].LastError != "boom" || list[0].LastRunOK {
		t.Fatalf("失败结果没记录: %+v", list[0])
	}
	m.RecordResult("demo", nil)
	list = m.List()
	if list[0].LastError != "" || !list[0].LastRunOK {
		t.Fatalf("成功结果没记录: %+v", list[0])
	}
}

func TestManagerAuthLifecycle(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(filepath.Join(dir, "source-state.json"), source.EmptyRegistry())
	pkg := testPackage(t, "auth.json")
	if err := m.SetBuiltins([]*Package{pkg}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	const id = "demo-auth"
	if m.HasAuth(id) {
		t.Fatal("初始不应有凭据")
	}
	if err := m.SetAuth(id, "session=abc"); err != nil {
		t.Fatal(err)
	}
	if !m.HasAuth(id) {
		t.Fatal("保存后应有凭据")
	}
	list := m.List()
	if len(list) != 1 || !list[0].AuthConfigured || list[0].AuthType != "cookie" {
		t.Fatalf("列表里的登录状态不对: %+v", list)
	}
	if err := m.ClearAuth(id); err != nil {
		t.Fatal(err)
	}
	if m.HasAuth(id) {
		t.Fatal("清除后不应再有凭据")
	}
}
