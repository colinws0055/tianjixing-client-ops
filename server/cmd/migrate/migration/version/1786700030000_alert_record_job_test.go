package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	alertmodels "tianjixing/client-ops/app/alert/models"
	jobmodels "tianjixing/client-ops/app/jobs/models"
	common "tianjixing/client-ops/common/models"
)

// openPreAlertRecordDB 建出迁移前已有的版本表与任务表，alert_record 尚不存在。
func openPreAlertRecordDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&common.Migration{}, &jobmodels.SysJob{}); err != nil {
		t.Fatalf("automigrate sys_migration/sys_job: %v", err)
	}
	return db
}

// 迁移必须建表、让 idem_key 唯一索引真实生效，并记录 alert 所属版本。
func TestAlertRecordMigrationCreatesTable(t *testing.T) {
	db := openPreAlertRecordDB(t)
	if err := _1786700030000AlertRecordJob(db, "alert-1786700030000", "alert"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !db.Migrator().HasTable(&alertmodels.AlertRecord{}) {
		t.Fatal("alert_record 未建出")
	}
	if !db.Migrator().HasIndex(&alertmodels.AlertRecord{}, "uk_alert_record_idem_key") {
		t.Fatal("idem_key 唯一索引未建")
	}

	first := alertmodels.AlertRecord{Type: alertmodels.TypeResourceExpire, ObjectId: 1, IdemKey: "resource_expire:1:30", Status: alertmodels.StatusPending}
	if err := db.Create(&first).Error; err != nil {
		t.Fatalf("插入首条提醒: %v", err)
	}
	duplicate := alertmodels.AlertRecord{Type: alertmodels.TypeResourceExpire, ObjectId: 1, IdemKey: "resource_expire:1:30", Status: alertmodels.StatusPending}
	if err := db.Create(&duplicate).Error; err == nil {
		t.Fatal("idem_key 唯一索引未生效：重复提醒插入成功")
	}

	var versionRow common.Migration
	if err := db.Where("version = ?", "alert-1786700030000").First(&versionRow).Error; err != nil {
		t.Fatalf("迁移未记录版本行: %v", err)
	}
	if versionRow.AppCode != "alert" {
		t.Fatalf("app_code = %q, want alert", versionRow.AppCode)
	}
}

// 模拟版本行尚未写入时中断后的重跑：建表与任务种子均可重入。
func TestAlertRecordMigrationIsRepeatable(t *testing.T) {
	db := openPreAlertRecordDB(t)
	if err := _1786700030000AlertRecordJob(db, "alert-1786700030000", "alert"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "alert-1786700030000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700030000AlertRecordJob(db, "alert-1786700030000", "alert"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var versionCount int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "alert-1786700030000").Count(&versionCount).Error; err != nil {
		t.Fatal(err)
	}
	if versionCount != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", versionCount)
	}
	var jobCount int64
	if err := db.Model(&jobmodels.SysJob{}).Where("invoke_target = ?", "AlertScan").Count(&jobCount).Error; err != nil {
		t.Fatal(err)
	}
	if jobCount != 1 {
		t.Fatalf("重跑后 AlertScan 任务 = %d 行, want 1", jobCount)
	}
}

// 每日提醒任务的 cron 与调用目标必须和 jobs 注册表一致。
func TestAlertRecordMigrationSeedsAlertScanJob(t *testing.T) {
	db := openPreAlertRecordDB(t)
	if err := _1786700030000AlertRecordJob(db, "alert-1786700030000", "alert"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var job jobmodels.SysJob
	if err := db.Where("invoke_target = ?", "AlertScan").First(&job).Error; err != nil {
		t.Fatalf("AlertScan 种子未插入: %v", err)
	}
	if job.JobType != 2 || job.CronExpression != "0 0 9 * * *" || job.Status != 2 || job.Concurrent != 2 {
		t.Fatalf("任务字段不符: type=%d cron=%q status=%d concurrent=%d", job.JobType, job.CronExpression, job.Status, job.Concurrent)
	}
}
