package jobs

import (
	"context"
	"errors"
	"time"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"

	alertservice "tianjixing/client-ops/app/alert/service"
)

// AlertScanJob 提醒扫描任务（PRD F17）：sys_job 配置 invoke_target=AlertScan、
// cron `0 0 9 * * *`（每日 09:00）。种子由迁移 1786700030000 写入。
// cron 无 HTTP 请求上下文，按任务约定使用 sdk.Runtime.GetDb() 默认租户库。
type AlertScanJob struct{}

// Exec 执行一次四类提醒扫描。arg 预留（sys_job.args 透传），当前无参数语义。
func (t AlertScanJob) Exec(arg interface{}) error {
	_ = arg
	db := sdk.Runtime.GetDb()
	if db == nil {
		return errors.New("数据库连接未初始化（sdk.Runtime.GetDb 为空）")
	}
	start := time.Now()
	created, sent, err := alertservice.ScanAll(db.WithContext(context.Background()), time.Now(), alertservice.New())
	if err != nil {
		return err
	}
	log.Infof("[Job] AlertScan 提醒扫描完成：新增 %d，发送 %d，耗时 %v", created, sent, time.Since(start))
	return nil
}
