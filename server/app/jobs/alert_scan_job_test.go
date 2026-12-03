package jobs

import "testing"

// 注册表键必须与 sys_job 种子的 invoke_target=AlertScan 完全一致。
func TestAlertScanRegisteredInJobList(t *testing.T) {
	InitJob()
	if jobList["AlertScan"] == nil {
		t.Fatal("jobList 缺少 AlertScan：每日提醒任务将查无此任务")
	}
}
