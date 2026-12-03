package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	common "tianjixing/client-ops/common/models"
)

// openPreStatusDB 建出迁移前的库形状：checklist_item 表无 status 列，
// 并留两行存量数据用于验证回填。
func openPreStatusDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatalf("automigrate sys_migration: %v", err)
	}
	if err := db.AutoMigrate(&checklistmodels.ChecklistItem{}); err != nil {
		t.Fatalf("automigrate checklist_item: %v", err)
	}
	// 存量行先按当前模型写入，再撤掉本迁移负责加的列与索引，
	// 得到 1786700014000 时代的表形状。
	rows := []checklistmodels.ChecklistItem{
		{ProjectId: 1, ItemName: "存量项甲", Form: checklistmodels.FormWeb, Sort: 1},
		{ProjectId: 1, ItemName: "存量项乙", Form: checklistmodels.FormWeb, Sort: 2},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("seed rows: %v", err)
	}
	// 迁移体的探测键取结构体字段名「Status」（GORM 的 LookIndex 按字段名
	// 解析索引名 idx_checklist_item_status），MySQL 与 SQLite 同一规则。
	if err := db.Migrator().DropIndex(&checklistmodels.ChecklistItem{}, "Status"); err != nil {
		t.Fatalf("drop status index: %v", err)
	}
	if err := db.Migrator().DropColumn(&checklistmodels.ChecklistItem{}, "status"); err != nil {
		t.Fatalf("drop status column: %v", err)
	}
	return db
}

// 迁移加上 status 列与索引，存量行由 NOT NULL DEFAULT '未收集' 回填。
func TestChecklistStatusMigrationAddsColumnAndBackfills(t *testing.T) {
	db := openPreStatusDB(t)

	if err := _1786700021000ChecklistStatus(db, "checklist-1786700021000", "checklist"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if !db.Migrator().HasColumn(&checklistmodels.ChecklistItem{}, "status") {
		t.Fatal("status column was not added")
	}
	if !db.Migrator().HasIndex(&checklistmodels.ChecklistItem{}, "Status") {
		t.Fatal("status index was not created")
	}

	var rows []checklistmodels.ChecklistItem
	if err := db.Where("project_id = ?", 1).Order("sort asc").Find(&rows).Error; err != nil {
		t.Fatalf("read items: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	for _, r := range rows {
		if r.Status != checklistmodels.StatusPending {
			t.Errorf("存量项 %q status = %q, want 未收集（默认值回填）", r.ItemName, r.Status)
		}
	}
}

// 迁移记录自己的版本行，app_code 取注册时归属的 checklist。
func TestChecklistStatusMigrationRecordsItsVersion(t *testing.T) {
	db := openPreStatusDB(t)

	if err := _1786700021000ChecklistStatus(db, "checklist-1786700021000", "checklist"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var got common.Migration
	if err := db.Where("version = ?", "checklist-1786700021000").First(&got).Error; err != nil {
		t.Fatalf("迁移未记录版本行（下次启动会重复执行）：%v", err)
	}
	if got.AppCode != "checklist" {
		t.Errorf("app_code = %q, want checklist", got.AppCode)
	}
}

// 迁移体可重跑：DDL 先探测后执行，重跑不报错（对应框架层
// 「失败重试/重跑 no-op」的两条路径）。
func TestChecklistStatusMigrationIsRepeatable(t *testing.T) {
	db := openPreStatusDB(t)

	if err := _1786700021000ChecklistStatus(db, "checklist-1786700021000", "checklist"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	// 模拟一次执行中途失败：版本行未留下，DDL 已生效，重试必须不报错。
	if err := db.Where("version = ?", "checklist-1786700021000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700021000ChecklistStatus(db, "checklist-1786700021000", "checklist"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var n int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "checklist-1786700021000").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", n)
	}
}
