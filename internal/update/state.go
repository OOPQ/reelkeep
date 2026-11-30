package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type State struct {
	FromVersion   string `json:"fromVersion"`
	ToVersion     string `json:"toVersion"`
	BackupName    string `json:"backupName,omitempty"`
	InstallerPath string `json:"installerPath,omitempty"`
	StartedAt     string `json:"startedAt"`
	Signed        bool   `json:"signed"`
	SignatureErr  string `json:"signatureError,omitempty"`
}

func StatePath(dataDir string) string {
	return filepath.Join(dataDir, "update-state.json")
}

func ReadState(dataDir string) (State, bool) {
	b, err := os.ReadFile(StatePath(dataDir))
	if err != nil {
		return State{}, false
	}
	var st State
	if json.Unmarshal(b, &st) != nil {
		return State{}, false
	}
	return st, true
}

func WriteState(dataDir string, st State) error {
	if st.StartedAt == "" {
		st.StartedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	tmp := StatePath(dataDir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, StatePath(dataDir))
}

type LocalInstaller struct {
	Version string
	Path    string
	ModTime string
}

func ListInstallers(dir string) []LocalInstaller {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []LocalInstaller{}
	}
	out := make([]LocalInstaller, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(strings.ToLower(name), "reelkeep-setup-") || !strings.HasSuffix(strings.ToLower(name), ".exe") {
			continue
		}
		version := strings.TrimSuffix(strings.TrimPrefix(name, "Reelkeep-Setup-"), ".exe")
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, LocalInstaller{Version: version, Path: filepath.Join(dir, name), ModTime: info.ModTime().Format("2006-01-02 15:04:05")})
	}
	sort.Slice(out, func(i, j int) bool { return newer(out[i].Version, out[j].Version) })
	return out
}

// PreviousInstaller 选择严格低于当前版本的最高安装包。
func PreviousInstaller(dir, current string) (LocalInstaller, bool) {
	for _, item := range ListInstallers(dir) {
		if item.Version == current {
			continue
		}
		if newer(current, item.Version) {
			return item, true
		}
	}
	return LocalInstaller{}, false
}
