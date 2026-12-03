package service

import (
	"errors"
	"strings"
	"testing"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/project/models"
)

// 置「待交付」时挂清单缺失校验：项目尚有未确认（未收集/已收集）的清单项
// 则拒绝，ErrChecklistIncomplete 可判别，且信息含缺失项名。
func TestTransitionToPendingDeliveryRejectedWhileItemsMissing(t *testing.T) {
	db := openDB(t, "TestTransitionToPendingDeliveryRejectedWhileItemsMissing")
	p := &models.Project{ProjectName: "缺项项目", Forms: "web"}
	if err := CreateProject(db, p, 1); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	err := Transition(db, p.ProjectId, models.StatusPendingDelivery, 1, allowAll)
	if !errors.Is(err, ErrChecklistIncomplete) {
		t.Fatalf("有缺失项时置待交付应返回 ErrChecklistIncomplete，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "域名（及实名信息）") {
		t.Errorf("错误信息应含缺失项名（域名（及实名信息））：%v", err)
	}
	if got := statusOf(t, db, p.ProjectId); got != models.StatusInProgress {
		t.Fatalf("被拒后状态变了：%s", got)
	}
}

// 全部清单项已确认 → 置「待交付」通过。
func TestTransitionToPendingDeliveryPassesWhenAllConfirmed(t *testing.T) {
	db := openDB(t, "TestTransitionToPendingDeliveryPassesWhenAllConfirmed")
	p := &models.Project{ProjectName: "齐全项目", Forms: "web"}
	if err := CreateProject(db, p, 1); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if err := db.Model(&checklistmodels.ChecklistItem{}).Where("project_id = ?", p.ProjectId).
		Update("status", checklistmodels.StatusConfirmed).Error; err != nil {
		t.Fatal(err)
	}

	if err := Transition(db, p.ProjectId, models.StatusPendingDelivery, 1, allowAll); err != nil {
		t.Fatalf("全部已确认时置待交付应成功：%v", err)
	}
	if got := statusOf(t, db, p.ProjectId); got != models.StatusPendingDelivery {
		t.Fatalf("状态 = %s, want 待交付", got)
	}
}

// 置「已交付」不受清单影响：缺失校验只挂在流向「待交付」上。
func TestTransitionToDeliveredIgnoresChecklist(t *testing.T) {
	db := openDB(t, "TestTransitionToDeliveredIgnoresChecklist")
	id := insertProject(t, db, models.StatusPendingDelivery)
	item := checklistmodels.ChecklistItem{
		ProjectId: id, ItemName: "未确认项", Form: checklistmodels.FormWeb,
		Sort: 1, Status: checklistmodels.StatusPending,
	}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}

	if err := Transition(db, id, models.StatusDelivered, 1, allowAll); err != nil {
		t.Fatalf("置已交付不应受清单影响：%v", err)
	}
	if got := statusOf(t, db, id); got != models.StatusDelivered {
		t.Fatalf("状态 = %s, want 已交付", got)
	}
}
