package rule

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/source"
)

func TestManagerImportEnableRemove(t *testing.T) {
	dir := t.TempDir()
	reg := source.EmptyRegistry()
	m := NewManager(dir, reg)
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	data := readFile(t, "demo.json")

	p, err := m.Import(data, false)
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if p.ID != "demo" {
		t.Fatalf("id 不对: %s", p.ID)
	}
	if _, ok := os.ReadFile(filepath.Join(dir, "demo.json")); ok != nil {
		t.Fatalf("文件没写进去: %v", ok)
	}
	if _, ok := reg.Get("demo"); !ok {
		t.Fatal("导入后应出现在注册表")
	}
	if list := m.List(); len(list) != 1 || !list[0].Enabled {
		t.Fatalf("列表不对: %+v", list)
	}

	// 重复导入不带 overwrite 应报 ErrExists
	_, err = m.Import(data, false)
	if !errors.Is(err, ErrExists) {
		t.Fatalf("应返回 ErrExists，实际 %v", err)
	}
	if _, err := m.Import(data, true); err != nil {
		t.Fatalf("覆盖导入失败: %v", err)
	}

	// 禁用后应从注册表消失，且状态落盘
	if err := m.SetEnabled("demo", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("demo"); ok {
		t.Fatal("禁用后不应还在注册表")
	}

	m2 := NewManager(dir, reg)
	if errs := m2.LoadAll(); len(errs) != 0 {
		t.Fatalf("重新加载: %v", errs)
	}
	list := m2.List()
	if len(list) != 1 || list[0].Enabled {
		t.Fatalf("禁用状态没持久化: %+v", list)
	}

	// 导出内容应可再次解析
	raw, err := m2.Export("demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(raw, "export.json"); err != nil {
		t.Fatalf("导出的 JSON 无法解析: %v", err)
	}

	if err := m2.Remove("demo"); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("demo"); ok {
		t.Fatal("删除后不应还在注册表")
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.json")); !os.IsNotExist(err) {
		t.Fatalf("文件应已删除: %v", err)
	}
}

func TestManagerRejectsBuiltinCollision(t *testing.T) {
	dir := t.TempDir()
	reg := source.EmptyRegistry()
	reg.Register("demo", func() source.Source { return nil })
	m := NewManager(dir, reg)
	_, err := m.Import(readFile(t, "demo.json"), false)
	if err == nil {
		t.Fatal("与内置实现同 id 应被拒绝")
	}
}

func TestManagerBuiltinsFromMemory(t *testing.T) {
	dir := t.TempDir()
	reg := source.EmptyRegistry()
	m := NewManager(dir, reg)
	pkg, err := Parse(readFile(t, "demo.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetBuiltins([]*Package{pkg}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	list := m.List()
	if len(list) != 1 || list[0].Origin != "builtin" || list[0].Path != "" {
		t.Fatalf("内置源列表不对: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.json")); !os.IsNotExist(err) {
		t.Fatalf("内置源不应写入磁盘: %v", err)
	}
	if _, ok := reg.Get("demo"); !ok {
		t.Fatal("内置源应注册到 Registry")
	}
	if err := m.Remove("demo"); err == nil {
		t.Fatal("内置源不允许删除")
	}
	if _, err := m.Import(readFile(t, "demo.json"), true); err == nil {
		t.Fatal("内置源同 id 不允许导入覆盖")
	}
	raw, err := m.Export("demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(raw, "builtin.json"); err != nil {
		t.Fatalf("内置源导出不可解析: %v", err)
	}
}

func TestManagerIgnoresSeededBuiltinFile(t *testing.T) {
	dir := t.TempDir()
	reg := source.EmptyRegistry()
	m := NewManager(dir, reg)
	pkg, err := Parse(readFile(t, "demo.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo.json"), readFile(t, "demo.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.SetBuiltins([]*Package{pkg}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	list := m.List()
	if len(list) != 1 || list[0].Origin != "builtin" {
		t.Fatalf("旧内置文件应被忽略: %+v", list)
	}
}

func TestManagerBuiltinEnabledStatePersists(t *testing.T) {
	dir := t.TempDir()
	reg := source.EmptyRegistry()
	m := NewManager(dir, reg)
	pkg, err := Parse(readFile(t, "demo.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetBuiltins([]*Package{pkg}); err != nil {
		t.Fatal(err)
	}
	if errs := m.LoadAll(); len(errs) != 0 {
		t.Fatalf("LoadAll: %v", errs)
	}
	if err := m.SetEnabled("demo", false); err != nil {
		t.Fatal(err)
	}
	m2 := NewManager(dir, source.EmptyRegistry())
	if err := m2.SetBuiltins([]*Package{pkg}); err != nil {
		t.Fatal(err)
	}
	if errs := m2.LoadAll(); len(errs) != 0 {
		t.Fatalf("reload: %v", errs)
	}
	list := m2.List()
	if len(list) != 1 || list[0].Enabled || list[0].Origin != "builtin" {
		t.Fatalf("内置源禁用状态未持久化: %+v", list)
	}
}

func TestManagerRecordResult(t *testing.T) {
	dir := t.TempDir()
	reg := source.EmptyRegistry()
	m := NewManager(dir, reg)
	if _, err := m.Import(readFile(t, "demo.json"), false); err != nil {
		t.Fatal(err)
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
	root := t.TempDir()
	m := NewManager(filepath.Join(root, "sources"), source.EmptyRegistry())
	pkg, err := os.ReadFile(filepath.Join("testdata", "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Import(pkg, true); err != nil {
		t.Fatalf("导入源包失败: %v", err)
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
