package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectChecksumsSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	old := PublicKey
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	defer func() { PublicKey = old }()
	t.Setenv("REELKEEP_REQUIRE_SIGNED_UPDATE", "")

	sum := sha256.Sum256([]byte("installer"))
	line := hex.EncodeToString(sum[:]) + "  Reelkeep-Setup-1.2.0.exe\n"
	sig := ed25519.Sign(priv, []byte(line))
	mux := http.NewServeMux()
	mux.HandleFunc("/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(line)) })
	mux.HandleFunc("/SHA256SUMS.sig", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(sig) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	assets := []Asset{
		{Name: "SHA256SUMS", URL: srv.URL + "/SHA256SUMS"},
		{Name: "SHA256SUMS.sig", URL: srv.URL + "/SHA256SUMS.sig"},
	}
	sums, info, err := InspectChecksums(context.Background(), srv.Client(), assets)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Present || !info.Verified || sums["Reelkeep-Setup-1.2.0.exe"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("sums=%v info=%+v", sums, info)
	}

	// 篡改清单必须失败
	mux.HandleFunc("/bad", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(line + "tampered\n")) })
	assets[0].URL = srv.URL + "/bad"
	if _, _, err := InspectChecksums(context.Background(), srv.Client(), assets); err == nil {
		t.Fatal("篡改后的清单不应通过")
	}
}

func TestInspectChecksumsUnsignedAndRequired(t *testing.T) {
	old := PublicKey
	PublicKey = ""
	defer func() { PublicKey = old }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("abc  file.exe\n"))
	}))
	defer srv.Close()
	assets := []Asset{{Name: "SHA256SUMS", URL: srv.URL}}

	t.Setenv("REELKEEP_REQUIRE_SIGNED_UPDATE", "")
	warn := SignatureInfo{}
	out, warn, err := InspectChecksums(context.Background(), srv.Client(), assets)
	if err != nil || warn.Present || warn.Verified || out["file.exe"] != "abc" {
		t.Fatalf("unsigned fallback: %v %+v %v", out, warn, err)
	}

	t.Setenv("REELKEEP_REQUIRE_SIGNED_UPDATE", "1")
	if _, _, err := InspectChecksums(context.Background(), srv.Client(), assets); err == nil {
		t.Fatal("强制签名时缺签名应失败")
	}
}

func TestPreviousInstaller(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Reelkeep-Setup-1.0.0.exe", "Reelkeep-Setup-1.1.0.exe", "Reelkeep-Setup-1.2.0.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, ok := PreviousInstaller(dir, "1.2.0")
	if !ok || got.Version != "1.1.0" {
		t.Fatalf("previous = %+v %v", got, ok)
	}
	if _, ok := PreviousInstaller(dir, "0.9.0"); ok {
		t.Fatal("低于当前版本时不应回滚")
	}
}
