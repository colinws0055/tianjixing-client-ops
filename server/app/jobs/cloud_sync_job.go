package jobs

import (
	"context"
	"errors"
	"time"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"

	"tianjixing/client-ops/app/cloud/provider/aliyun"
	cloudservice "tianjixing/client-ops/app/cloud/service"
)

// CloudSyncJob 云资源同步任务（PRD F13）：sys_job 配置 invoke_target=CloudSync、
// cron `0 0 2 * * *`（每日 02:00 错峰）。种子由迁移 1786700025000 写入。
//
// DB 句柄：cron 任务没有 HTTP 请求上下文，取不到 e.Orm——「一律用 e.Orm」
// 是请求路径的规则（多租户依赖请求解析），此处按 docs/architecture.md 的
// 任务约定走进程级 sdk.Runtime.GetDb()（默认租户库），是 cron 的既定例外面。
type CloudSyncJob struct{}

// Exec 执行一次全量云资源同步。arg 预留（sys_job.args 透传），当前无参数语义。
func (t CloudSyncJob) Exec(arg interface{}) error {
	_ = arg
	db := sdk.Runtime.GetDb()
	if db == nil {
		return errors.New("数据库连接未初始化（sdk.Runtime.GetDb 为空）")
	}
	start := time.Now()
	if err := cloudservice.SyncAll(db.WithContext(context.Background()), aliyun.New()); err != nil {
		return err
	}
	log.Infof("[Job] CloudSync 云资源同步完成，耗时 %v", time.Since(start))
	return nil
}
