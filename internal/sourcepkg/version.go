// Package sourcepkg owns source package storage concerns that are independent of
// whether the source is declarative or native.
package sourcepkg

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type VersionStore struct {
	SourcesDir string
}

func (s VersionStore) NativeRoot(id string) string {
	return filepath.Join(s.SourcesDir, ".native", id)
}

func (s VersionStore) VersionDir(id, version string) string {
	return filepath.Join(s.NativeRoot(id), version)
}

// ListVersions 返回含 source.json 的版本目录，新的在前。
func (s VersionStore) ListVersions(id string) []string {
	root := s.NativeRoot(id)
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), "source.json")); err == nil {
			out = append(out, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

func (s VersionStore) ReadVersion(id, version string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.NativeRoot(id), version, "source.json"))
}

func (s VersionStore) BackupManifest(manifestPath string) error {
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath+".bak", b, 0o644)
}

// ReadBundleManifest 读取 .rkx 里的 source.json。
func ReadBundleManifest(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("不是有效的 .rkx/zip: %w", err)
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.ToLower(path.Base(filepath.ToSlash(f.Name))) != "source.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 256<<10))
		_ = rc.Close()
		return b, err
	}
	return nil, errors.New(".rkx 缺少 source.json")
}

// ExtractBundle 解压 .rkx 到临时目录，并返回包内 source.json 的原始内容。
// 调用方负责解析/校验 manifest；这里只处理安全的文件落盘。
func ExtractBundle(data []byte, dest string) (manifest []byte, err error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("不是有效的 .rkx/zip: %w", err)
	}
	var manifestFile *zip.File
	manifestDir := ""
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if f.FileInfo().IsDir() || strings.ToLower(path.Base(name)) != "source.json" {
			continue
		}
		manifestFile = f
		manifestDir = path.Dir(name)
		if manifestDir == "." {
			manifestDir = ""
		}
		break
	}
	if manifestFile == nil {
		return nil, errors.New(".rkx 缺少 source.json")
	}
	rc, err := manifestFile.Open()
	if err != nil {
		return nil, err
	}
	manifest, err = io.ReadAll(io.LimitReader(rc, 256<<10))
	_ = rc.Close()
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		rel := name
		if manifestDir != "" {
			if !strings.HasPrefix(name, manifestDir+"/") {
				continue
			}
			rel = strings.TrimPrefix(name, manifestDir+"/")
		}
		rel = path.Clean(rel)
		if rel == "." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") || strings.Contains(rel, ":") {
			continue
		}
		if strings.ToLower(path.Base(rel)) == "source.json" {
			continue
		}
		dst := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		in, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.Create(dst)
		if err != nil {
			_ = in.Close()
			return nil, err
		}
		_, copyErr := io.Copy(out, io.LimitReader(in, 128<<20))
		_ = in.Close()
		_ = out.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if strings.HasPrefix(rel, "extractor/") {
			_ = os.Chmod(dst, 0o755)
		}
	}
	return manifest, nil
}
