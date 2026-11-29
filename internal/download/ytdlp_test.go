package download

import "testing"

func TestApplyYtDlpProgressKeepsMax(t *testing.T) {
	m := &Manager{}
	task := &Task{}
	m.applyYtDlpProgress(task, 1024, 4096)
	if task.M.Bytes != 1024 || task.M.Total != 4096 {
		t.Fatalf("进度未写入: %+v", task.M)
	}
	// 分离音视频会分两次下载，第二次从 0 开始；不能让进度条倒退。
	m.applyYtDlpProgress(task, 512, 2048)
	if task.M.Bytes != 1024 || task.M.Total != 4096 {
		t.Fatalf("进度不应倒退: %+v", task.M)
	}
}
