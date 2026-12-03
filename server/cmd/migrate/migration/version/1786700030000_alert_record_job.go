package version

import (
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/alert/models"
	jobmodels "tianjixing/client-ops/app/jobs/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建提醒记录表 alert_record（PRD F17，idem_key 唯一索引）并种子每日提醒任务。
// 迁移使用独立会话、建表先探测、任务按 invoke_target 查重，版本记录最后写，
// 因而执行中断后可安全重跑。注册归属 alert，版本行为 alert-1786700030000。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("alert").SetVersion(migration.GetFilename(fileName), _1786700030000AlertRecordJob)
}

// 由本迁移建成的表。schema_coverage_test 据此确认 deleted_at 已有转换保证。
var alertRecordTables = []string{"alert_record"}

const alertScanJobInvokeTarget = "AlertScan"

func _1786700030000AlertRecordJob(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	if !migrator.HasTable(&models.AlertRecord{}) {
		if err := migrator.AutoMigrate(new(models.AlertRecord)); err != nil {
			return err
		}
	}
	if s.Dialector.Name() == "mysql" {
		// 幂等：列已是目标定义时 MODIFY 无害，失败重试路径重跑不报错。
		for _, table := range alertRecordTables {
			if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
				return err
			}
		}
	}

	// sys_job 种子（幂等）：每日 09:00 执行，禁止并发，只补缺失行。
	var count int64
	if err := s.Model(&jobmodels.SysJob{}).
		Where("invoke_target = ?", alertScanJobInvokeTarget).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		job := jobmodels.SysJob{
			JobName:        "提醒扫描",
			JobGroup:       "DEFAULT",
			JobType:        2,             // ExecJob
			CronExpression: "0 0 9 * * *", // 每日 09:00（秒字段在最前）
			InvokeTarget:   alertScanJobInvokeTarget,
			MisfirePolicy:  1,
			Concurrent:     2, // 禁止并发
			Status:         2, // 启用
		}
		if err := s.Create(&job).Error; err != nil {
			return err
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
