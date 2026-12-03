package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/upload/models"
	common "tianjixing/client-ops/common/models"
)

// openPreMaterialDB 建出迁移前的库形状：只有 sys_migration，没有 material_file。
func openPreMaterialDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatalf("automigrate sys_migration: %v", err)
	}
	return db
}

// 迁移建出 material_file，索引自带，且一行插入读回走通全部业务列——
// HasTable 为真不代表列形状可用（1786700007000 同款钉子）。
func TestMaterialFileMigrationCreatesTable(t *testing.T) {
	db := openPreMaterialDB(t)

	if err := _1786700022000MaterialFile(db, "upload-1786700022000", "upload"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if !db.Migrator().HasTable(&models.MaterialFile{}) {
		t.Fatal("material_file 未建出")
	}
	// 迁移体的探测键取结构体字段名，GORM 按字段名解析索引名。
	if !db.Migrator().HasIndex(&models.MaterialFile{}, "ChecklistItemId") {
		t.Fatal("checklist_item_id 索引未建")
	}

	row := models.MaterialFile{
		ChecklistItemId: 7,
		OriginalName:    "营业执照.jpg",
		StoredName:      "0f14d0a1-7b2e-4c3f-9d1e-52a6b8c9d0e1.jpg",
		Size:            2048,
		Channel:         models.ChannelMiniapp,
		UploaderId:      3,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("insert material_file: %v", err)
	}
	var got models.MaterialFile
	if err := db.Where("checklist_item_id = ?", 7).First(&got).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.StoredName != row.StoredName || got.Size != 2048 || got.Channel != models.ChannelMiniapp {
		t.Fatalf("读回不一致: %+v", got)
	}
}

// 迁移记录自己的版本行，app_code 取注册时归属的 upload。
func TestMaterialFileMigrationRecordsItsVersion(t *testing.T) {
	db := openPreMaterialDB(t)

	if err := _1786700022000MaterialFile(db, "upload-1786700022000", "upload"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var got common.Migration
	if err := db.Where("version = ?", "upload-1786700022000").First(&got).Error; err != nil {
		t.Fatalf("迁移未记录版本行（下次启动会重复执行）：%v", err)
	}
	if got.AppCode != "upload" {
		t.Errorf("app_code = %q, want upload", got.AppCode)
	}
}

// 迁移体可重跑：建表先探测，模拟执行中途失败（版本行未留、表已在）后
// 重试不报错，版本行不重复（框架层按 sys_migration 去重）。
func TestMaterialFileMigrationIsRepeatable(t *testing.T) {
	db := openPreMaterialDB(t)

	if err := _1786700022000MaterialFile(db, "upload-1786700022000", "upload"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "upload-1786700022000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700022000MaterialFile(db, "upload-1786700022000", "upload"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var n int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "upload-1786700022000").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", n)
	}
}
