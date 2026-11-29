package ytdlp

import (
	"encoding/json"
	"testing"

	yt "github.com/OOPQ/reelkeep/internal/ytdlp"
)

func TestRowFromInfo(t *testing.T) {
	info := yt.Info{
		ID: "abc123", Title: "Demo", WebpageURL: "https://example.com/watch/abc123",
		Thumbnail: "https://example.com/cover.jpg", Duration: 125.4,
		UploadDate: "20260102", ViewCount: 1234, LikeCount: 56,
		Extractor: "Example", ExtractorKey: "Example",
		Formats: []yt.Format{{
			FormatID: "18", URL: "https://cdn.example.com/v.mp4", Ext: "mp4",
			VCodec: "avc1", ACodec: "mp4a", Width: 1280, Height: 720,
			Protocol: "https", HTTPHeaders: map[string]string{"User-Agent": "x", "Cookie": "secret"},
		}},
		Subtitles: map[string][]yt.Subtitle{"en": {{Ext: "vtt", URL: "https://x/en.vtt"}}},
	}
	row, err := RowFromInfo(info, info.WebpageURL)
	if err != nil {
		t.Fatal(err)
	}
	if row.Token != "example@abc123" || row.Source != "example" || row.SourceID != "abc123" {
		t.Fatalf("token/source 不对: %+v", row)
	}
	if row.URL != info.WebpageURL || row.DownloadKind != "ytdlp" {
		t.Fatalf("Provider 行应统一走 yt-dlp: %+v", row)
	}
	if row.Seconds != "125" || row.Duration != "02:05" || row.Res != "1280x720" {
		t.Fatalf("时长/分辨率不对: %+v", row)
	}
	if row.PageURL == "" || row.CoverURL == "" || row.Uploaded != "2026-01-02" {
		t.Fatalf("页面/封面/日期不对: %+v", row)
	}
	var extra map[string]any
	if err := json.Unmarshal([]byte(row.Extra), &extra); err != nil {
		t.Fatalf("extra 不是 JSON: %v", err)
	}
	if extra["formatId"] != "18" {
		t.Fatalf("extra formatId = %v", extra["formatId"])
	}
	if row.DownloadHeaders != "" {
		t.Fatalf("Provider 行不应保存直链 headers: %q", row.DownloadHeaders)
	}
}

func TestRowFromInfoProviderToken(t *testing.T) {
	info := yt.Info{
		ID: "dQw4w9WgXcQ", Title: "Demo", WebpageURL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		Extractor: "Youtube", ExtractorKey: "Youtube",
		Formats: []yt.Format{{URL: "https://cdn/v.mp4", Ext: "mp4", VCodec: "avc1", ACodec: "mp4a", Width: 1280, Height: 720}},
	}
	row, err := RowFromInfo(info, info.WebpageURL)
	if err != nil {
		t.Fatal(err)
	}
	if row.Token != "youtube@dQw4w9WgXcQ" || row.Source != "youtube" || row.Site != "YouTube" {
		t.Fatalf("provider token 不对: %+v", row)
	}
}

func TestRowFromInfoRejectsDRM(t *testing.T) {
	info := yt.Info{ID: "x", WebpageURL: "https://example.com/x", HasDRM: "true", Formats: []yt.Format{{URL: "https://cdn/v.mp4", VCodec: "avc1", ACodec: "mp4a"}}}
	if _, err := RowFromInfo(info, info.WebpageURL); err == nil {
		t.Fatal("DRM 视频应直接拒绝")
	}
}

func TestRowFromInfoNeedsMerge(t *testing.T) {
	info := yt.Info{ID: "x", WebpageURL: "https://example.com/x", Formats: []yt.Format{
		{URL: "https://cdn/v.mp4", VCodec: "avc1", ACodec: "none", Width: 1920, Height: 1080},
		{URL: "https://cdn/a.m4a", VCodec: "none", ACodec: "mp4a"},
	}}
	row, err := RowFromInfo(info, "https://example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	if row.DownloadKind != "ytdlp" || row.URL != "https://example.com/x" {
		t.Fatalf("应走 yt-dlp 合并下载: %+v", row)
	}
	if row.Res != "1920x1080" {
		t.Fatalf("res = %q", row.Res)
	}
}
