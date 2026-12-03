package service

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/checklist/models"
	projectmodels "tianjixing/client-ops/app/project/models"
)

// openItemDB 在清单两张表之外再建项目表：AddItem 落库前要校验目标项目归属。
func openItemDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db := openChecklistDB(t, name)
	if err := db.AutoMigrate(&projectmodels.Project{}); err != nil {
		t.Fatalf("automigrate project: %v", err)
	}
	return db
}

// insertProject 落一行项目，归属由用例指定。
func insertProject(t *testing.T, db *gorm.DB, createBy int) projectmodels.Project {
	t.Helper()
	p := projectmodels.Project{ProjectName: "示例项目", Forms: "web", Status: projectmodels.StatusInProgress}
	p.CreateBy = createBy
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("insert project: %v", err)
	}
	return p
}

// 手工补项：初始状态固定「未收集」，操作人落 create_by。
func TestAddItemStartsPending(t *testing.T) {
	db := openItemDB(t, "TestAddItemStartsPending")
	p := insertProject(t, db, 1)

	it := &models.ChecklistItem{ProjectId: p.ProjectId, ItemName: "手工补充项", Form: models.FormWeb, Sort: 9}
	if err := AddItem(db, it, 7, allowAll); err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	if it.Id == 0 {
		t.Fatal("新增后应回写自增主键")
	}
	var row models.ChecklistItem
	if err := db.First(&row, it.Id).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != models.StatusPending {
		t.Errorf("新增项状态 = %q, want %q（初始未收集）", row.Status, models.StatusPending)
	}
	if row.CreateBy != 7 {
		t.Errorf("create_by = %d, want 7", row.CreateBy)
	}
}

// 不存在的 projectId：拒绝且不落行，不产生孤儿清单行。
func TestAddItemRejectsUnknownProject(t *testing.T) {
	db := openItemDB(t, "TestAddItemRejectsUnknownProject")

	it := &models.ChecklistItem{ProjectId: 99999, ItemName: "孤儿项", Form: models.FormWeb, Sort: 1}
	if err := AddItem(db, it, 7, allowAll); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("不存在的项目应返回 ErrProjectNotFound，得到 %v", err)
	}
	if it.Id != 0 {
		t.Errorf("被拒后不应回写主键：%d", it.Id)
	}
	var n int64
	if err := db.Model(&models.ChecklistItem{}).Where("project_id = ?", 99999).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("被拒后仍落了 %d 行孤儿清单项", n)
	}
}

// 数据范围外的 projectId：以 project 表 scope 校验归属，视同不存在；
// 本人项目照常可补项。
func TestAddItemOutOfScopeIsNotFound(t *testing.T) {
	db := openItemDB(t, "TestAddItemOutOfScopeIsNotFound")
	other := insertProject(t, db, 2) // 他人项目（create_by = 2）

	scope := selfScopeOn(t, "project", 1)
	it := &models.ChecklistItem{ProjectId: other.ProjectId, ItemName: "越权补项", Form: models.FormWeb, Sort: 1}
	if err := AddItem(db, it, 1, scope); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("本人范围向他人项目补项应返回 ErrProjectNotFound，得到 %v", err)
	}
	var n int64
	if err := db.Model(&models.ChecklistItem{}).Where("project_id = ?", other.ProjectId).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("越权补项仍落了 %d 行", n)
	}

	own := insertProject(t, db, 1) // 本人项目（create_by = 1）
	it2 := &models.ChecklistItem{ProjectId: own.ProjectId, ItemName: "本人补项", Form: models.FormWeb, Sort: 1}
	if err := AddItem(db, it2, 1, scope); err != nil {
		t.Fatalf("本人项目应可补项：%v", err)
	}
	if it2.Status != models.StatusPending {
		t.Errorf("补项状态 = %q, want %q", it2.Status, models.StatusPending)
	}
}

// 编辑只改项名与排序，status 一律走确认接口，不得经编辑改动。
func TestUpdateItemChangesNameAndSortOnly(t *testing.T) {
	db := openChecklistDB(t, "TestUpdateItemChangesNameAndSortOnly")
	it := insertItem(t, db, 4, "旧名", models.StatusCollected, 1, 1)

	upd := &models.ChecklistItem{Id: it.Id, ItemName: "新名", Sort: 12}
	if err := UpdateItem(db, upd, 8, allowAll); err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	var row models.ChecklistItem
	if err := db.First(&row, it.Id).Error; err != nil {
		t.Fatal(err)
	}
	if row.ItemName != "新名" || row.Sort != 12 {
		t.Fatalf("编辑后 = (%q, %d), want (新名, 12)", row.ItemName, row.Sort)
	}
	if row.Status != models.StatusCollected {
		t.Errorf("编辑不得改动 status（只能走确认接口）：%q", row.Status)
	}
	if row.UpdateBy != 8 {
		t.Errorf("update_by = %d, want 8", row.UpdateBy)
	}
}

// 编辑越权 scope：数据范围外的项视同不存在。
func TestUpdateItemOutOfScopeIsNotFound(t *testing.T) {
	db := openChecklistDB(t, "TestUpdateItemOutOfScopeIsNotFound")
	other := insertItem(t, db, 4, "他人项", models.StatusPending, 1, 2)
	scope := selfScope(t, 1)
	upd := &models.ChecklistItem{Id: other.Id, ItemName: "越权改名", Sort: 2}
	if err := UpdateItem(db, upd, 1, scope); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("本人范围改他人清单项应返回 ErrItemNotFound，得到 %v", err)
	}
	var row models.ChecklistItem
	if err := db.First(&row, other.Id).Error; err != nil {
		t.Fatal(err)
	}
	if row.ItemName != "他人项" {
		t.Fatalf("越权编辑后项名被改动：%q", row.ItemName)
	}
}

// 删除是物理删：行不残留（含软删除行），与 GenerateForProject 的清旧策略一致。
func TestDeleteItemRemovesPhysically(t *testing.T) {
	db := openChecklistDB(t, "TestDeleteItemRemovesPhysically")
	it := insertItem(t, db, 6, "待删项", models.StatusPending, 1, 1)
	if err := DeleteItem(db, it.Id, allowAll, ""); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	var n int64
	if err := db.Unscoped().Model(&models.ChecklistItem{}).Where("id = ?", it.Id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("应物理删除，行仍残留（Unscoped 计数 = %d）", n)
	}
}

// 删除越权 scope：数据范围外的项视同不存在。
func TestDeleteItemOutOfScopeIsNotFound(t *testing.T) {
	db := openChecklistDB(t, "TestDeleteItemOutOfScopeIsNotFound")
	other := insertItem(t, db, 6, "他人项", models.StatusPending, 1, 2)
	scope := selfScope(t, 1)
	if err := DeleteItem(db, other.Id, scope, ""); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("本人范围删他人清单项应返回 ErrItemNotFound，得到 %v", err)
	}
	var n int64
	if err := db.Unscoped().Model(&models.ChecklistItem{}).Where("id = ?", other.Id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("越权删除后行被删除，Unscoped 计数 = %d, want 1", n)
	}
}
