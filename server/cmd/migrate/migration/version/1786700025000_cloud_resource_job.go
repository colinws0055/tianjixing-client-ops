package version

import (
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/cloud/models"
	jobmodels "tianjixing/client-ops/app/jobs/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建云资源表 cloud_resource（PRD F13，含 (account_id, instance_id) 唯一
// 索引与 sale_price 列）+ 种子 sys_job「云资源同步」任务（每日 02:00）。
//
// 迁移体在独立会话中执行，原因与 1786700024000 相同：迁移框架传入的
// db 句柄被同进程所有迁移共享，Session(NewDB: true) 让会话句柄每次链式
// 调用克隆 Statement。DDL 在 MySQL 隐式提交，不包事务，写成可重跑：
// 建表先探测后执行、种子按 invoke_target 查重（幂等，重跑不重复插入）、
// 版本记录最后写。
//
// 注册走 ForApp("cloud")，版本行落 cloud-1786700025000。
// AutoMigrate 只建出可空的毫秒标记列，MySQL 上再按 1786700014000
// 先例收紧为 NOT NULL DEFAULT 0；该 DDL 是 MySQL 方言（MODIFY），
// SQLite 走不到这一步，列本就是整型默认 0。
//
// sys_job 字段语义参照 app/jobs 模块：JobType=2 为 ExecJob、status=2 为
// 启用、Concurrent=2 禁止并发；JobGroup/MisfirePolicy 取表内既有行
// （job_id 1/2）的取值习惯（DEFAULT/1）。种子用运行时模型
// app/jobs/models.SysJob（1786700003000 之后不用冻结的迁移模型）。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("cloud").SetVersion(migration.GetFilename(fileName), _1786700025000CloudResourceJob)
}

// 由本迁移建成的表。schema_coverage_test 据此确认它已有迁移保证。
var cloudResourceTables = []string{"cloud_resource"}

// cloudSyncJobInvokeTarget 与 jobs.InitJob 注册表的键一致。
const cloudSyncJobInvokeTarget = "CloudSync"

func _1786700025000CloudResourceJob(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	if !migrator.HasTable(&models.CloudResource{}) {
		if err := migrator.AutoMigrate(new(models.CloudResource)); err != nil {
			return err
		}
	}
	if s.Dialector.Name() == "mysql" {
		// 幂等：列已是目标定义时 MODIFY 无害，失败重试路径重跑不报错。
		for _, table := range cloudResourceTables {
			if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
				return err
			}
		}
	}
	// sys_job 种子（幂等）：按 invoke_target 查重，只在不存在时插入。
	var count int64
	if err := s.Model(&jobmodels.SysJob{}).
		Where("invoke_target = ?", cloudSyncJobInvokeTarget).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		job := jobmodels.SysJob{
			JobName:        "云资源同步",
			JobGroup:       "DEFAULT",
			JobType:        2,               // ExecJob
			CronExpression: "0 0 2 * * *",   // 每日 02:00（秒字段在最前，错峰）
			InvokeTarget:   "CloudSync",     // jobs.InitJob 注册表键
			MisfirePolicy:  1,               // 参照表内既有行取值习惯
			Concurrent:     2,               // 禁止并发
			Status:         2,               // 启用
		}
		if err := s.Create(&job).Error; err != nil {
			return err
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
