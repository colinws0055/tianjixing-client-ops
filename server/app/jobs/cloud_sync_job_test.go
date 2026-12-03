package jobs

import "testing"

// TestCloudSyncRegisteredInJobList 注册表键必须与 sys_job 种子的
// invoke_target（CloudSync，迁移 1786700025000）一致：键名漂移会让 cron
// 每晚静默空跑（ExecJob.Run 对未注册目标只记一条 "job nil" 警告）。
func TestCloudSyncRegisteredInJobList(t *testing.T) {
	InitJob()
	if jobList["CloudSync"] == nil {
		t.Fatal("jobList 缺少 CloudSync：sys_job 种子的 invoke_target 将查无此任务")
	}
}
