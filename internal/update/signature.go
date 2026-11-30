package update

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// PublicKey 是构建时注入的 Ed25519 公钥（base64 raw 32B）。
// 未配置时仍允许旧 Release 走 SHA256-only，但会标记 unsigned。
var PublicKey = ""

type SignatureInfo struct {
	Present  bool   `json:"present"`
	Verified bool   `json:"verified"`
	Required bool   `json:"required"`
	Error    string `json:"error,omitempty"`
}

func SignatureRequired() bool {
	v := strings.TrimSpace(os.Getenv("REELKEEP_REQUIRE_SIGNED_UPDATE"))
	return v == "1" || strings.EqualFold(v, "true")
}

func SignatureAsset(assets []Asset) (Asset, bool) {
	for _, a := range assets {
		if strings.EqualFold(a.Name, "SHA256SUMS.sig") {
			return a, true
		}
	}
	return Asset{}, false
}

func fetchBytes(ctx context.Context, client *http.Client, url string, max int64) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Reelkeep-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, max))
}

func VerifyDetached(data, sig []byte) error {
	keyText := strings.TrimSpace(PublicKey)
	if keyText == "" {
		return fmt.Errorf("当前版本没有内置更新公钥，无法验证签名")
	}
	rawKey, err := base64.StdEncoding.DecodeString(keyText)
	if err != nil || len(rawKey) != ed25519.PublicKeySize {
		return fmt.Errorf("内置更新公钥格式无效")
	}
	rawSig := sig
	if len(rawSig) != ed25519.SignatureSize {
		decoded, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
		if derr != nil || len(decoded) != ed25519.SignatureSize {
			return fmt.Errorf("更新签名格式无效")
		}
		rawSig = decoded
	}
	if !ed25519.Verify(ed25519.PublicKey(rawKey), data, rawSig) {
		return fmt.Errorf("更新签名校验失败")
	}
	return nil
}

// InspectChecksums 下载 SHA256SUMS（以及可选的 .sig），校验后返回文件哈希。
func InspectChecksums(ctx context.Context, client *http.Client, assets []Asset) (map[string]string, SignatureInfo, error) {
	var sumsURL string
	for _, a := range assets {
		name := strings.ToLower(a.Name)
		if name == "sha256sums" || name == "sha256sums.txt" {
			sumsURL = a.URL
			break
		}
	}
	if sumsURL == "" {
		return nil, SignatureInfo{}, fmt.Errorf("Release 里没有 SHA256SUMS")
	}
	data, err := fetchBytes(ctx, client, sumsURL, 1<<20)
	if err != nil {
		return nil, SignatureInfo{}, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		out[baseName(name)] = strings.ToLower(fields[0])
	}
	info := SignatureInfo{Required: SignatureRequired()}
	sigAsset, ok := SignatureAsset(assets)
	if !ok {
		if info.Required {
			return out, info, fmt.Errorf("更新未签名，当前配置要求必须签名")
		}
		return out, info, nil
	}
	info.Present = true
	sig, err := fetchBytes(ctx, client, sigAsset.URL, 1<<20)
	if err != nil {
		info.Error = err.Error()
		return out, info, err
	}
	if err := VerifyDetached(data, sig); err != nil {
		info.Error = err.Error()
		return out, info, err
	}
	info.Verified = true
	return out, info, nil
}

func baseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
