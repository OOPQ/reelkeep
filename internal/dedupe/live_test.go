package dedupe

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRunnerWithCzkawka 只在设置了 CZKAWKA_CLI_PATH 时运行，避免 CI 依赖外部二进制。
func TestRunnerWithCzkawka(t *testing.T) {
	cli := os.Getenv("CZKAWKA_CLI_PATH")
	if cli == "" {
		t.Skip("设置 CZKAWKA_CLI_PATH 后运行")
	}
	dir := t.TempDir()
	// 生成一张足够大的噪声图并复制一份，确保 Czkawka 的图片最小大小过滤不会跳过。
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	rnd := rand.New(rand.NewSource(1))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			img.Set(x, y, color.RGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), 255})
		}
	}
	for _, name := range []string{"a.png", "b.png"} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	data := make([]byte, 32*1024)
	_, _ = rand.New(rand.NewSource(2)).Read(data)
	for _, name := range []string{"a.mp4", "b.mp4"} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	r := Runner{Path: cli, WorkDir: t.TempDir(), Threads: 2}
	images, err := r.Scan(ctx, KindImage, dir)
	if err != nil {
		t.Fatalf("image scan: %v", err)
	}
	if len(images) != 1 || len(images[0].Entries) != 2 {
		t.Fatalf("相似图片结果不对: %+v", images)
	}
	exact, err := r.Scan(ctx, KindExact, dir)
	if err != nil {
		t.Fatalf("exact scan: %v", err)
	}
	if len(exact) != 1 || len(exact[0].Entries) != 2 {
		t.Fatalf("完全重复结果不对: %+v", exact)
	}
}
