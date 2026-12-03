package download

import (
	"testing"

	goytdlp "github.com/lrstanley/go-ytdlp"
)

func progress(status goytdlp.ProgressStatus, id string, downloaded, total int) goytdlp.ProgressUpdate {
	return goytdlp.ProgressUpdate{
		Status:          status,
		ID:              id,
		DownloadedBytes: downloaded,
		TotalBytes:      total,
	}
}

func TestApplyYtDlpProgressAggregatesSplitFormats(t *testing.T) {
	m := &Manager{}
	task := &Task{}
	m.applyYtDlpProgress(task, progress(goytdlp.ProgressStatusDownloading, "video", 1024, 4096))
	if task.M.Bytes != 1024 || task.M.Total != 4096 || task.phase != "downloading" {
		t.Fatalf("进度未写入: %+v phase=%q", task.M, task.phase)
	}
	// 视频轨下完，音频轨从 0 开始：总量应是两轨之和，已下载量不能倒退。
	m.applyYtDlpProgress(task, progress(goytdlp.ProgressStatusFinished, "video", 4096, 4096))
	m.applyYtDlpProgress(task, progress(goytdlp.ProgressStatusDownloading, "audio", 512, 2048))
	if task.M.Bytes != 4608 || task.M.Total != 6144 {
		t.Fatalf("分轨进度聚合不对: %+v", task.M)
	}
	// 重复回调同一进度不应让数字倒退。
	m.applyYtDlpProgress(task, progress(goytdlp.ProgressStatusDownloading, "audio", 512, 2048))
	if task.M.Bytes != 4608 || task.M.Total != 6144 {
		t.Fatalf("进度不应倒退: %+v", task.M)
	}
	m.applyYtDlpProgress(task, progress(goytdlp.ProgressStatusPostProcessing, "merge", 0, 0))
	if task.phase != "merging" {
		t.Fatalf("合并阶段未映射: %q", task.phase)
	}
}
