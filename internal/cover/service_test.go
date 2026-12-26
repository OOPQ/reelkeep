package cover

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func testJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 4), G: uint8(y * 5), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestHostCircuit(t *testing.T) {
	s := NewService(Deps{})
	if !s.HostAllowed("bad.example") {
		t.Fatal("新 host 应允许")
	}
	for i := 0; i < 3; i++ {
		s.HostResult("bad.example", false)
	}
	if s.HostAllowed("bad.example") {
		t.Fatal("连续失败后应熔断")
	}
	s.HostResult("good.example", true)
	if !s.HostAllowed("good.example") {
		t.Fatal("成功 host 不应熔断")
	}
}

func TestPathsUseUIDAndFallBackToToken(t *testing.T) {
	dirs := Deps{CoversDir: t.TempDir(), ThumbsDir: t.TempDir()}
	s := NewService(dirs)
	if got := filepath.Base(s.CoverPath("a@1")); got != "a@1.jpg" {
		t.Fatalf("legacy cover path = %q", got)
	}
	s = NewService(Deps{
		CoversDir:   dirs.CoversDir,
		ThumbsDir:   dirs.ThumbsDir,
		UIDForToken: func(token string) string { return map[string]string{"a@1": "uid-1"}[token] },
	})
	if got := filepath.Base(s.CoverPath("a@1")); got != "uid-1.jpg" {
		t.Fatalf("uid cover path = %q", got)
	}
	if got := filepath.Base(s.ThumbPath("a@1")); got != "uid-1.jpg" {
		t.Fatalf("uid thumb path = %q", got)
	}
	if s.HasCover("a@1") {
		t.Fatal("不存在的封面不应命中")
	}
	if err := os.MkdirAll(dirs.CoversDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.CoverPath("a@1"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	if !s.HasCover("a@1") {
		t.Fatal("已写入的封面应命中")
	}
}

func TestSaveCoverNormalizesAndMakesThumb(t *testing.T) {
	s := NewService(Deps{CoversDir: t.TempDir(), ThumbsDir: t.TempDir()})
	raw := testJPEG(t)
	if err := s.SaveCover("tok@1", raw); err != nil {
		t.Fatal(err)
	}
	coverPath := s.CoverPath("tok@1")
	b, err := os.ReadFile(coverPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(b, raw) {
		t.Fatal("PNG 应被归一化成 JPEG")
	}
	if _, err := os.Stat(s.ThumbPath("tok@1")); err != nil {
		t.Fatalf("缩略图未生成: %v", err)
	}
	if FileVersion(coverPath) == "" {
		t.Fatal("FileVersion 不应为空")
	}
	if _, err := os.Stat(s.ThumbPath("tok@1")); err != nil {
		t.Fatal(err)
	}
	// 非法图片应报错且不落盘
	if err := s.SaveCover("tok@2", []byte("not an image")); err == nil {
		t.Fatal("非法图片应报错")
	}
	if _, err := os.Stat(s.CoverPath("tok@2")); err == nil {
		t.Fatal("非法图片不应落盘")
	}
}

func TestRefForMissingFileDegradesToRetry(t *testing.T) {
	s := NewService(Deps{CoversDir: t.TempDir(), ThumbsDir: t.TempDir()})
	ref := s.RefFor("tok@1", model.CoverRef{UID: "uid-1", State: "ready"})
	if ref.State != "retry" || ref.Error == "" {
		t.Fatalf("缺文件应降级为 retry: %+v", ref)
	}
	ref = s.RefFor("tok@1", model.CoverRef{UID: "uid-1", State: "queued"})
	if ref.State != "queued" {
		t.Fatalf("queued 不应被改写: %+v", ref)
	}
	ref = s.RefFor("tok@1", model.CoverRef{})
	if ref.State != "unavailable" {
		t.Fatalf("空状态应为 unavailable: %+v", ref)
	}
}

func TestCoverMapRoundTrip(t *testing.T) {
	s := NewService(Deps{DataDir: t.TempDir()})
	if got := s.ReadCoverMap(); len(got) != 0 {
		t.Fatalf("初始 cover-map 应为空: %v", got)
	}
	want := map[string]string{"tok@1": "tok@1_1.000_x.jpg"}
	if err := s.WriteCoverMap(want); err != nil {
		t.Fatal(err)
	}
	got := s.ReadCoverMap()
	if got["tok@1"] != want["tok@1"] {
		t.Fatalf("cover-map = %v", got)
	}
}

func TestCoverUIDFallback(t *testing.T) {
	row := model.Row{Source: "qise", SourceID: "abc", Token: "qise@abc", UID: "u1"}
	if got := CoverUID(row); got != "u1" {
		t.Fatalf("应使用已有 UID: %q", got)
	}
	row.UID = ""
	got := CoverUID(row)
	if got == "" {
		t.Fatal("无 UID 时应按来源/ID/token 推导")
	}
	if got != CoverUID(row) {
		t.Fatal("推导结果应稳定")
	}
}
