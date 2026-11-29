package api

import (
	"testing"

	"github.com/OOPQ/reelkeep/internal/model"
)

func TestMergeScrapedPreservesLocalFields(t *testing.T) {
	dst := model.Row{
		Token: "ytdlp@1", Title: "old", Status: "done", Fav: "1", Rating: "5",
		FileName: "a.mp4", FilePath: "D:/media/a.mp4", FileSize: "123", FileAddedAt: "2026-01-01 00:00:00",
		PlayCount: "3", LastPlay: "2026-01-02 00:00:00", Note: "keep",
	}
	src := model.Row{
		Token: "ytdlp@1", Title: "new", URL: "https://cdn/a.mp4", DownloadKind: "http",
		DownloadHeaders: `{"Referer":"https://example.com"}`, Seconds: "12", Res: "1280x720",
	}
	mergeScraped(&dst, src, "2026-11-28 12:00:00")
	if dst.Title != "new" || dst.URL != "https://cdn/a.mp4" || dst.DownloadKind != "http" {
		t.Fatalf("抓取字段没更新: %+v", dst)
	}
	if dst.DownloadHeaders == "" {
		t.Fatalf("下载头没更新: %+v", dst)
	}
	if dst.FileName != "a.mp4" || dst.FilePath != "D:/media/a.mp4" || dst.FileSize != "123" || dst.FileAddedAt == "" {
		t.Fatalf("本地文件字段被覆盖: %+v", dst)
	}
	if dst.Status != "done" || dst.Fav != "1" || dst.Rating != "5" || dst.PlayCount != "3" || dst.Note != "keep" {
		t.Fatalf("用户字段被覆盖: %+v", dst)
	}
}
