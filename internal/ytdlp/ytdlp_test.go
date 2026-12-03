package ytdlp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	goytdlp "github.com/lrstanley/go-ytdlp"

	"github.com/OOPQ/reelkeep/internal/netproxy"
)

func TestValidateURL(t *testing.T) {
	ok := []string{"https://example.com/watch?v=1", "http://cdn.example.com/a.mp4"}
	for _, raw := range ok {
		if _, err := ValidateURL(raw); err != nil {
			t.Fatalf("应该允许 %s: %v", raw, err)
		}
	}
	bad := []string{"", "file:///etc/passwd", "http://127.0.0.1/x", "http://192.168.1.2/x", "http://localhost/x", "-https://example.com"}
	for _, raw := range bad {
		if _, err := ValidateURL(raw); err == nil {
			t.Fatalf("应该拒绝 %s", raw)
		}
	}
}

func TestBestDirectPrefersProgressive(t *testing.T) {
	info := Info{Formats: []Format{
		{FormatID: "137", URL: "https://cdn/v.mp4", Ext: "mp4", VCodec: "avc1", ACodec: "none", Height: 1080, TBR: 4500, Protocol: "https"},
		{FormatID: "18", URL: "https://cdn/p.mp4", Ext: "mp4", VCodec: "avc1", ACodec: "mp4a", Height: 360, TBR: 800, Protocol: "https"},
		{FormatID: "140", URL: "https://cdn/a.m4a", Ext: "m4a", VCodec: "none", ACodec: "mp4a", TBR: 128, Protocol: "https"},
	}}
	got, err := info.BestDirect()
	if err != nil {
		t.Fatal(err)
	}
	if got.FormatID != "18" || got.Mode != "http" {
		t.Fatalf("应选音视频合一的 18，得到 %+v", got)
	}
}

func TestBestDirectHLS(t *testing.T) {
	info := Info{Formats: []Format{
		{FormatID: "hls-720", URL: "https://cdn/master.m3u8", Ext: "mp4", VCodec: "avc1", ACodec: "mp4a", Height: 720, Protocol: "m3u8_native"},
	}}
	got, err := info.BestDirect()
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != "hls" {
		t.Fatalf("HLS 地址应标记为 hls，得到 %+v", got)
	}
}

func TestBestDirectNoMuxed(t *testing.T) {
	info := Info{Formats: []Format{
		{FormatID: "137", URL: "https://cdn/v.mp4", Ext: "mp4", VCodec: "avc1", ACodec: "none"},
		{FormatID: "140", URL: "https://cdn/a.m4a", Ext: "m4a", VCodec: "none", ACodec: "mp4a"},
	}}
	if _, err := info.BestDirect(); !errors.Is(err, ErrNeedsMerge) {
		t.Fatalf("只有分离流时应返回 ErrNeedsMerge: %v", err)
	}
}

func TestBestDirectUsesRequestedFormats(t *testing.T) {
	// yt-dlp 已经选好一个音视频合一的格式：直接用它，不再自己打分。
	info := Info{RequestedFormats: []Format{{
		FormatID: "18", URL: "https://cdn/p.mp4", Ext: "mp4", VCodec: "avc1", ACodec: "mp4a",
	}}}
	got, err := info.BestDirect()
	if err != nil {
		t.Fatal(err)
	}
	if got.FormatID != "18" || got.URL != "https://cdn/p.mp4" {
		t.Fatalf("应使用 yt-dlp 选中的格式: %+v", got)
	}

	// yt-dlp 选了视频轨 + 音频轨：交给 yt-dlp 合并。
	split := Info{
		RequestedFormats: []Format{
			{FormatID: "137", URL: "https://cdn/v.mp4", VCodec: "avc1", ACodec: "none"},
			{FormatID: "140", URL: "https://cdn/a.m4a", VCodec: "none", ACodec: "mp4a"},
		},
		Formats: []Format{
			{FormatID: "137", URL: "https://cdn/v.mp4", VCodec: "avc1", ACodec: "none"},
			{FormatID: "140", URL: "https://cdn/a.m4a", VCodec: "none", ACodec: "mp4a"},
		},
	}
	if _, err := split.BestDirect(); !errors.Is(err, ErrNeedsMerge) {
		t.Fatalf("分离流应返回 ErrNeedsMerge: %v", err)
	}
}

func TestExtractCommandUsesYtDlpDefaults(t *testing.T) {
	c := New("")
	fake := filepath.Join(t.TempDir(), "yt-dlp.exe")
	if err := os.WriteFile(fake, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	c.path = fake
	cmd := c.command(netproxy.NewConfig("manual", "http://127.0.0.1:7890"), `D:\cookies.txt`).JsRuntimes(`bun:C:\bun.exe`)
	built := cmd.BuildCommand(context.Background(), "https://example.com/watch?v=1")
	joined := strings.Join(built.Args, " ")
	for _, want := range []string{
		"--ignore-config", "--no-playlist", "--socket-timeout", "--format bv*+ba/b",
		"--proxy http://127.0.0.1:7890", `--cookies D:\cookies.txt`,
		`--js-runtimes bun:C:\bun.exe`, "https://example.com/watch?v=1",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("参数缺少 %q: %s", want, joined)
		}
	}
}

func TestMinimalCommandDropsNewFlags(t *testing.T) {
	c := New("")
	fake := filepath.Join(t.TempDir(), "yt-dlp.exe")
	if err := os.WriteFile(fake, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	c.path = fake
	built := c.minimalCommand(netproxy.NewConfig("system", ""), "").BuildCommand(context.Background(), "https://example.com/watch?v=1")
	joined := strings.Join(built.Args, " ")
	if !strings.Contains(joined, "--format bv*+ba/b") {
		t.Fatalf("minimal command missing format: %s", joined)
	}
	for _, unwanted := range []string{"--format-sort", "--no-colors", "--socket-timeout", "--retries"} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("minimal command should drop %s: %s", unwanted, joined)
		}
	}
}

func TestFromExtractedWithoutFormatDoesNotPanic(t *testing.T) {
	info := fromExtracted(&goytdlp.ExtractedInfo{}, 0)
	if info.ID != "" || info.HasDRM != "" {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestFromExtracted(t *testing.T) {
	title := "Demo"
	thumb := "https://example.com/cover.jpg"
	webpage := "https://example.com/watch/abc123"
	duration := 125.4
	width, height := 1280.0, 720.0
	formatID := "18"
	ext := "mp4"
	vcodec, acodec := "avc1", "mp4a"
	uploadDate := "20260102"
	extractor := "Example"
	protocol := "https"
	views, likes := 1234.0, 56.0
	info := fromExtracted(&goytdlp.ExtractedInfo{
		ExtractedFormat:  &goytdlp.ExtractedFormat{Protocol: &protocol, Width: &width, Height: &height},
		ID:               "abc123",
		Title:            &title,
		Thumbnail:        &thumb,
		WebpageURL:       &webpage,
		Duration:         &duration,
		UploadDate:       &uploadDate,
		Extractor:        &extractor,
		ViewCount:        &views,
		LikeCount:        &likes,
		Formats:          []*goytdlp.ExtractedFormat{{FormatID: &formatID, URL: "https://cdn/v.mp4", Extension: &ext, VCodec: &vcodec, ACodec: &acodec, Width: &width, Height: &height, HTTPHeaders: map[string]string{"User-Agent": "x"}}},
		RequestedFormats: []*goytdlp.ExtractedFormat{{FormatID: &formatID, URL: "https://cdn/v.mp4", Extension: &ext, VCodec: &vcodec, ACodec: &acodec, Width: &width, Height: &height}},
	}, 0)
	if info.ID != "abc123" || info.Title != "Demo" || info.WebpageURL != webpage {
		t.Fatalf("基础字段不对: %+v", info)
	}
	if info.Duration != 125.4 || info.Width != 1280 || info.Height != 720 {
		t.Fatalf("时长/宽高不对: %+v", info)
	}
	if len(info.Formats) != 1 || info.Formats[0].FormatID != "18" || info.Formats[0].HTTPHeaders["User-Agent"] != "x" {
		t.Fatalf("格式映射不对: %+v", info.Formats)
	}
	if len(info.RequestedFormats) != 1 || info.RequestedFormats[0].URL != "https://cdn/v.mp4" {
		t.Fatalf("requested_formats 映射不对: %+v", info.RequestedFormats)
	}
	if info.UploadDate != "20260102" || info.ViewCount != 1234 || info.LikeCount != 56 {
		t.Fatalf("日期/计数不对: %+v", info)
	}
}

func TestFindJSRuntimeOff(t *testing.T) {
	if got := FindJSRuntime("off"); got != "" {
		t.Fatalf("off 应返回空: %q", got)
	}
}

func TestFindJSRuntimePath(t *testing.T) {
	p := filepath.Join(t.TempDir(), "deno.exe")
	if err := os.WriteFile(p, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := FindJSRuntime(p)
	if !strings.HasPrefix(got, "deno:") || !strings.EqualFold(got, "deno:"+p) {
		t.Fatalf("应识别显式路径: %q", got)
	}
}

func TestChecksumFor(t *testing.T) {
	sums := []byte("abc  yt-dlp.exe\n" + strings.Repeat("a", 64) + "  *yt-dlp_linux\n")
	if got := checksumFor(sums, "yt-dlp_linux"); got != strings.Repeat("a", 64) {
		t.Fatalf("checksum = %q", got)
	}
	if got := checksumFor(sums, "missing"); got != "" {
		t.Fatalf("missing = %q", got)
	}
}

func TestErrHintPhantomJS(t *testing.T) {
	msg := "ERROR: PhantomJS not found, Please download it from https://phantomjs.org/download.html"
	got := errHint(msg)
	if got == msg || !strings.Contains(got, "PhantomJS") {
		t.Fatalf("应把 PhantomJS 报错转成中文提示: %q", got)
	}
	if hint := errHint("ERROR: [vimeo] 7: The web client only works when logged-in."); !strings.Contains(hint, "登录") {
		t.Fatalf("登录类报错应提示 Cookie: %q", hint)
	}
	if hint := errHint("ERROR: No supported JavaScript runtime"); !strings.Contains(hint, "JavaScript runtime") {
		t.Fatalf("JS runtime 报错应给出提示: %q", hint)
	}
	plain := "ERROR: something odd"
	if got := errHint(plain); got != plain {
		t.Fatalf("匹配不到时应返回原文: %q", got)
	}
}
