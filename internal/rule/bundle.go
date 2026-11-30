package rule

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/sourcepkg"
)

const maxBundleBytes = 128 << 20

// ImportBundle 解包 .rkx（zip）：source.json + 原生 extractor 二进制。
func (m *Manager) ImportBundle(data []byte, overwrite bool) (*Package, error) {
	if len(data) == 0 {
		return nil, errors.New("内容为空")
	}
	if len(data) > maxBundleBytes {
		return nil, fmt.Errorf("源包超过 %d MB 上限", maxBundleBytes>>20)
	}
	raw, err := sourcepkg.ReadBundleManifest(data)
	if err != nil {
		return nil, err
	}
	p, err := Parse(raw, "")
	if err != nil {
		return nil, err
	}
	if p.Extractor == nil {
		return nil, errors.New("source.json 没有 extractor 段")
	}
	rawCmd := strings.TrimSpace(p.Extractor.Command)
	cmd := filepath.ToSlash(rawCmd)
	if rawCmd == "" || filepath.IsAbs(rawCmd) || strings.Contains(cmd, ":") || strings.HasPrefix(cmd, "/") || strings.HasPrefix(cmd, "../") || strings.Contains(cmd, "/../") {
		return nil, errors.New("extractor.command 必须是包内相对路径")
	}
	if existing, ok := m.Package(p.ID); ok && !overwrite {
		return nil, fmt.Errorf("%w：%s（如需更新请勾选覆盖）", ErrExists, existing.ID)
	}

	store := sourcepkg.VersionStore{SourcesDir: m.dir}
	versionDir := store.VersionDir(p.ID, p.Version)
	if _, err := os.Stat(versionDir); err == nil {
		versionDir += "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	tempDir := versionDir + ".tmp"
	_ = os.RemoveAll(tempDir)
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }
	if _, err := sourcepkg.ExtractBundle(data, tempDir); err != nil {
		cleanup()
		return nil, err
	}

	versionName := filepath.Base(versionDir)
	p.Extractor.Command = filepath.ToSlash(filepath.Join(".native", p.ID, versionName, filepath.FromSlash(strings.TrimPrefix(p.Extractor.Command, "./"))))
	manifestBytes, _ := json.MarshalIndent(p, "", "  ")
	if err := os.WriteFile(filepath.Join(tempDir, "source.json"), manifestBytes, 0o644); err != nil {
		cleanup()
		return nil, err
	}
	if err := os.Rename(tempDir, versionDir); err != nil {
		cleanup()
		return nil, err
	}
	imported, err := m.Import(manifestBytes, true)
	if err != nil {
		return nil, err
	}
	return imported, nil
}

// NativeVersions 返回已安装的 native 版本目录。
func (m *Manager) NativeVersions(id string) []string {
	return (sourcepkg.VersionStore{SourcesDir: m.dir}).ListVersions(id)
}

// RollbackNative 恢复某个已解包的 native 版本，不影响榜单快照。
func (m *Manager) RollbackNative(id, version string) (*Package, error) {
	store := sourcepkg.VersionStore{SourcesDir: m.dir}
	data, err := store.ReadVersion(id, version)
	if err != nil {
		return nil, fmt.Errorf("版本不存在: %s", version)
	}
	return m.Import(data, true)
}
