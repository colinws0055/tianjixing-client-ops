package version

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/cloud/models"
	jobmodels "tianjixing/client-ops/app/jobs/models"
	common "tianjixing/client-ops/common/models"
)

// openPreCloudResourceDB 建出迁移前的库形状：sys_migration 与 sys_job
//（1599190683659 早已建好）已存在，没有 cloud_resource。
func openPreCloudResourceDB(t *testing.T) *gorm.DB {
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

// 迁移建出 cloud_resource：唯一索引生效（同账号同实例二次插入被拒）、
// sale_price 列随表建好、可空 expire_at 落 NULL——HasTable 为真不代表
// 列形状可用（1786700007000 同款钉子）。
func TestCloudResourceMigrationCreatesTable(t *testing.T) {
	db := openPreCloudResourceDB(t)

	if err := _1786700025000CloudResourceJob(db, "cloud-1786700025000", "cloud"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if !db.Migrator().HasTable(&models.CloudResource{}) {
		t.Fatal("cloud_resource 未建出")
	}
	if !db.Migrator().HasIndex(&models.CloudResource{}, "uk_cloud_resource_account_instance") {
		t.Fatal("(account_id, instance_id) 唯一索引未建")
	}

	expire := time.Date(2027, 11, 14, 0, 0, 0, 0, time.UTC)
	row := models.CloudResource{
		AccountId: 3, Provider: "aliyun", Type: "ecs", InstanceId: "i-001",
		Name: "web", Region: "cn-hangzhou", Spec: "ecs.g6.large",
		ExpireAt: &expire, CostPrice: 12.5,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("insert cloud_resource: %v", err)
	}
	var got models.CloudResource
	if err := db.Where("account_id = ?", 3).First(&got).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.SalePrice != 0 {
		t.Fatalf("sale_price 应随表建好且默认 0，得到 %v", got.SalePrice)
	}
	if got.ExpireAt == nil || !got.ExpireAt.Equal(expire) {
		t.Fatal("expire_at 读回不一致")
	}

	// 可空列：不传 ExpireAt 的行落 NULL。
	row2 := models.CloudResource{AccountId: 3, InstanceId: "bucket-a", Type: "oss"}
	if err := db.Create(&row2).Error; err != nil {
		t.Fatalf("insert cloud_resource: %v", err)
	}
	var got2 models.CloudResource
	if err := db.First(&got2, row2.Id).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got2.ExpireAt != nil {
		t.Fatal("expire_at 应可空（读回应为 nil）")
	}

	// 唯一键：同账号同实例再插一行必须被拒。
	dup := models.CloudResource{AccountId: 3, InstanceId: "i-001"}
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("(account_id, instance_id) 唯一索引未生效：重复行插入成功")
	}
}

// 迁移记录自己的版本行，app_code 取注册时归属的 cloud。
func TestCloudResourceMigrationRecordsItsVersion(t *testing.T) {
	db := openPreCloudResourceDB(t)

	if err := _1786700025000CloudResourceJob(db, "cloud-1786700025000", "cloud"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var got common.Migration
	if err := db.Where("version = ?", "cloud-1786700025000").First(&got).Error; err != nil {
		t.Fatalf("迁移未记录版本行（下次启动会重复执行）：%v", err)
	}
	if got.AppCode != "cloud" {
		t.Errorf("app_code = %q, want cloud", got.AppCode)
	}
}

// 迁移体可重跑：模拟执行中途失败（版本行未留、表已在）后重试不报错，
// 版本行不重复（框架层按 sys_migration 去重）。
func TestCloudResourceMigrationIsRepeatable(t *testing.T) {
	db := openPreCloudResourceDB(t)

	if err := _1786700025000CloudResourceJob(db, "cloud-1786700025000", "cloud"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "cloud-1786700025000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700025000CloudResourceJob(db, "cloud-1786700025000", "cloud"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var n int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "cloud-1786700025000").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", n)
	}
}

// sys_job 种子：值与简报钉死（JobType=2、cron、invoke_target、status=2、
// Concurrent=2）一致；重跑（版本行已删、种子已在）不重复插入。
func TestCloudResourceMigrationSeedsSysJobOnce(t *testing.T) {
	db := openPreCloudResourceDB(t)

	if err := _1786700025000CloudResourceJob(db, "cloud-1786700025000", "cloud"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var job jobmodels.SysJob
	if err := db.Where("invoke_target = ?", "CloudSync").First(&job).Error; err != nil {
		t.Fatalf("sys_job 种子未插入：%v", err)
	}
	if job.JobName != "云资源同步" || job.JobType != 2 || job.CronExpression != "0 0 2 * * *" ||
		job.Status != 2 || job.Concurrent != 2 {
		t.Fatalf("种子字段不符简报：name=%q type=%d cron=%q status=%d concurrent=%d",
			job.JobName, job.JobType, job.CronExpression, job.Status, job.Concurrent)
	}

	// 幂等：删版本行重跑，种子仍只有一行。
	if err := db.Where("version = ?", "cloud-1786700025000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700025000CloudResourceJob(db, "cloud-1786700025000", "cloud"); err != nil {
		t.Fatalf("re-run: %v", err)
	}
	var n int64
	if err := db.Model(&jobmodels.SysJob{}).Where("invoke_target = ?", "CloudSync").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("重跑后 sys_job 种子 = %d 行, want 1（种子必须幂等）", n)
	}
}
