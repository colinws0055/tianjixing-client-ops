package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/common/actions"
)

// allowAll 是不做数据范围过滤的 scope，等价于「全部」数据权限。
func allowAll(d *gorm.DB) *gorm.DB { return d }

// selfScope 与生产路径一致：开启数据权限，按「本人」范围（create_by = 用户）过滤。
// 过滤键取 checklist_item 表名，与列表接口的通用 Index 内部一致。
func selfScope(t *testing.T, userId int) func(*gorm.DB) *gorm.DB {
	t.Helper()
	return selfScopeOn(t, "checklist_item", userId)
}

// selfScopeOn 开启数据权限并返回 table 表的「本人」范围 scope
// （AddItem 校验目标项目归属时用 project 表的 scope）。
func selfScopeOn(t *testing.T, table string, userId int) func(*gorm.DB) *gorm.DB {
	t.Helper()
	prev := config.ApplicationConfig.EnableDP
	config.ApplicationConfig.EnableDP = true
	t.Cleanup(func() { config.ApplicationConfig.EnableDP = prev })
	return actions.Permission(table, &actions.DataPermission{DataScope: actions.DataScopeSelf, UserId: userId})
}

// insertItem 直接落一行清单项，状态与归属由用例指定。
func insertItem(t *testing.T, db *gorm.DB, projectId int, name, status string, sort, createBy int) models.ChecklistItem {
	t.Helper()
	it := models.ChecklistItem{
		ProjectId: projectId,
		ItemName:  name,
		Form:      models.FormWeb,
		Sort:      sort,
		Status:    status,
	}
	it.CreateBy = createBy
	if err := db.Create(&it).Error; err != nil {
		t.Fatalf("insert item: %v", err)
	}
	return it
}

func itemStatus(t *testing.T, db *gorm.DB, id int) string {
	t.Helper()
	var it models.ChecklistItem
	if err := db.First(&it, id).Error; err != nil {
		t.Fatalf("load item: %v", err)
	}
	return it.Status
}

// 三态合法流转：只有「已收集 → 已确认」经 ConfirmItem 放行，
// 未收集与已确认一律拒绝，且错误信息带当前状态。
func TestConfirmItemOnlyAllowsCollectedToConfirmed(t *testing.T) {
	db := openChecklistDB(t, "TestConfirmItemOnlyAllowsCollectedToConfirmed")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusPending, 1, 1)

	// 未收集 → 确认：拒绝，状态不变。
	err := ConfirmItem(db, it.Id, 0, allowAll)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("未收集直接确认应被拒（ErrInvalidStatus），得到 %v", err)
	}
	if !strings.Contains(err.Error(), models.StatusPending) {
		t.Errorf("错误信息应含当前状态「%s」：%v", models.StatusPending, err)
	}
	if got := itemStatus(t, db, it.Id); got != models.StatusPending {
		t.Fatalf("被拒后状态变了：%s", got)
	}

	// 已收集 → 确认：成功。
	if err := db.Model(&models.ChecklistItem{}).Where("id = ?", it.Id).
		Update("status", models.StatusCollected).Error; err != nil {
		t.Fatal(err)
	}
	if err := ConfirmItem(db, it.Id, 0, allowAll); err != nil {
		t.Fatalf("已收集→已确认 应成功：%v", err)
	}
	if got := itemStatus(t, db, it.Id); got != models.StatusConfirmed {
		t.Fatalf("确认后状态 = %s, want 已确认", got)
	}

	// 已确认 → 再确认：拒绝（不可重复确认）。
	if err := ConfirmItem(db, it.Id, 0, allowAll); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("已确认再确认应被拒（ErrInvalidStatus），得到 %v", err)
	}
}

// ConfirmItem 越权 scope：数据范围外的项视同不存在（ErrItemNotFound），
// 本人范围内的项照常可确认。
func TestConfirmItemOutOfScopeIsNotFound(t *testing.T) {
	db := openChecklistDB(t, "TestConfirmItemOutOfScopeIsNotFound")
	other := insertItem(t, db, 1, "他人项", models.StatusCollected, 1, 2)
	scope := selfScope(t, 1)
	if err := ConfirmItem(db, other.Id, 0, scope); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("本人范围确认他人清单项应返回 ErrItemNotFound，得到 %v", err)
	}
	if got := itemStatus(t, db, other.Id); got != models.StatusCollected {
		t.Fatalf("越权确认后状态被改动：%s", got)
	}
	own := insertItem(t, db, 1, "本人项", models.StatusCollected, 2, 1)
	if err := ConfirmItem(db, own.Id, 0, scope); err != nil {
		t.Fatalf("本人项应可确认：%v", err)
	}
	if got := itemStatus(t, db, own.Id); got != models.StatusConfirmed {
		t.Fatalf("确认后状态 = %s, want 已确认", got)
	}
}

// MissingItems 返回项目里不是「已确认」的项（含未收集与已收集），
// 不混入其他项目，按 Sort（并列按 Id）排序。
func TestMissingItemsReturnsAllUnconfirmed(t *testing.T) {
	db := openChecklistDB(t, "TestMissingItemsReturnsAllUnconfirmed")
	insertItem(t, db, 9, "甲（未收集）", models.StatusPending, 1, 1)
	insertItem(t, db, 9, "乙（已收集）", models.StatusCollected, 2, 1)
	insertItem(t, db, 9, "丙（已确认）", models.StatusConfirmed, 3, 1)
	insertItem(t, db, 8, "他项目的项", models.StatusPending, 1, 1)

	got, err := MissingItems(db, 9)
	if err != nil {
		t.Fatalf("MissingItems: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("缺失项数 = %d, want 2（未收集与已收集，已确认不算缺失）：%v", len(got), got)
	}
	if got[0].ItemName != "甲（未收集）" || got[1].ItemName != "乙（已收集）" {
		t.Fatalf("缺失项 = %v, want 按排序返回甲、乙", got)
	}
}

// Expand / GenerateForProject 生成的清单项显式以「未收集」落库：
// GORM Create 对空串字段会插零值（''），绕过列默认值，故生成路径必须显式置状态。
func TestGeneratedItemsStartPending(t *testing.T) {
	db := openChecklistDB(t, "TestGeneratedItemsStartPending")
	seedDefaultTemplates(t, db)

	items, err := Expand(db, []string{models.FormWeb})
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("应展开出模板项")
	}
	for _, it := range items {
		if it.Status != models.StatusPending {
			t.Errorf("Expand 生成项 %q Status = %q, want %q", it.ItemName, it.Status, models.StatusPending)
		}
	}

	if _, err := GenerateForProject(db, 5, []string{models.FormWeb}); err != nil {
		t.Fatalf("GenerateForProject: %v", err)
	}
	var rows []models.ChecklistItem
	if err := db.Where("project_id = ?", 5).Order("sort asc").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("项目 5 应已生成清单项")
	}
	for _, r := range rows {
		if r.Status != models.StatusPending {
			t.Errorf("落库项 %q Status = %q, want %q", r.ItemName, r.Status, models.StatusPending)
		}
	}
}
