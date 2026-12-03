package version

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/cloud/models"
	common "tianjixing/client-ops/common/models"
)

// openPreCloudDB 建出迁移前的库形状：只有 sys_migration，没有 cloud_account。
func openPreCloudDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatalf("automigrate sys_migration: %v", err)
	}
	return db
}

// 迁移建出 cloud_account，customer_id 索引生效，一行插入读回走通全部业务列
//（含可空的 expire_at）——HasTable 为真不代表列形状可用（1786700007000 同款钉子）。
func TestCloudAccountMigrationCreatesTable(t *testing.T) {
	db := openPreCloudDB(t)

	if err := _1786700024000CloudAccount(db, "cloud-1786700024000", "cloud"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if !db.Migrator().HasTable(&models.CloudAccount{}) {
		t.Fatal("cloud_account 未建出")
	}
	// 迁移体的探测键取结构体字段名，GORM 按字段名解析索引名。
	if !db.Migrator().HasIndex(&models.CloudAccount{}, "CustomerId") {
		t.Fatal("customer_id 索引未建")
	}

	expire := time.Date(2027, 11, 14, 0, 0, 0, 0, time.UTC)
	// 密文值均为编造占位，不含真实凭据。
	row := models.CloudAccount{
		CustomerId: 7,
		Provider:   "aliyun",
		AkTail:     "y001",
		AkCipher:   "Y2lwaGVyLWFrLW5vdC1wbGFpbnRleHQtMQ==",
		SkCipher:   "Y2lwaGVyLXNrLW5vdC1wbGFpbnRleHQtMQ==",
		Purpose:    "生产环境",
		ExpireAt:   &expire,
		Status:     models.AccountStatusEnabled,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("insert cloud_account: %v", err)
	}
	var got models.CloudAccount
	if err := db.Where("customer_id = ?", 7).First(&got).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.AkTail != row.AkTail || got.Status != models.AccountStatusEnabled ||
		got.Purpose != row.Purpose || got.Provider != row.Provider {
		t.Fatalf("读回不一致: id=%d", got.Id)
	}
	if got.ExpireAt == nil || !got.ExpireAt.Equal(expire) {
		t.Fatal("expire_at 读回不一致")
	}

	// 可空列：不传 ExpireAt 的行落 NULL，读回 nil。
	row2 := models.CloudAccount{
		CustomerId: 8,
		AkCipher:   "Y2lwaGVyLWFr",
		SkCipher:   "Y2lwaGVyLXNr",
		Status:     models.AccountStatusEnabled,
	}
	if err := db.Create(&row2).Error; err != nil {
		t.Fatalf("insert cloud_account: %v", err)
	}
	var got2 models.CloudAccount
	if err := db.First(&got2, row2.Id).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got2.ExpireAt != nil {
		t.Fatal("expire_at 应可空（读回应为 nil）")
	}
}

// 迁移记录自己的版本行，app_code 取注册时归属的 cloud。
func TestCloudAccountMigrationRecordsItsVersion(t *testing.T) {
	db := openPreCloudDB(t)

	if err := _1786700024000CloudAccount(db, "cloud-1786700024000", "cloud"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var got common.Migration
	if err := db.Where("version = ?", "cloud-1786700024000").First(&got).Error; err != nil {
		t.Fatalf("迁移未记录版本行（下次启动会重复执行）：%v", err)
	}
	if got.AppCode != "cloud" {
		t.Errorf("app_code = %q, want cloud", got.AppCode)
	}
}

// 迁移体可重跑：建表先探测，模拟执行中途失败（版本行未留、表已在）后
// 重试不报错，版本行不重复（框架层按 sys_migration 去重）。
func TestCloudAccountMigrationIsRepeatable(t *testing.T) {
	db := openPreCloudDB(t)

	if err := _1786700024000CloudAccount(db, "cloud-1786700024000", "cloud"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "cloud-1786700024000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700024000CloudAccount(db, "cloud-1786700024000", "cloud"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var n int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "cloud-1786700024000").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", n)
	}
}
