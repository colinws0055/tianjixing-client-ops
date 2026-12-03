package service

import (
	"testing"

	auditmodels "tianjixing/client-ops/app/audit/models"
	"tianjixing/client-ops/app/checklist/models"
)

type checklistAuditLogRow struct {
	Id         int
	UserId     int
	Event      string
	ObjectType string
	ObjectId   int
	OldValue   string
	NewValue   string
}

func (*checklistAuditLogRow) TableName() string { return "audit_log" }

// 清单确认在业务事务内追加审计，前值/后值是三态状态字符串。
func TestConfirmItemWritesAuditLog(t *testing.T) {
	db := openChecklistDB(t, "TestConfirmItemWritesAuditLog")
	if err := db.AutoMigrate(&auditmodels.AuditLog{}); err != nil {
		t.Fatalf("automigrate audit_log: %v", err)
	}
	item := insertItem(t, db, 1, "域名（及实名信息）", models.StatusCollected, 1, 1)
	if err := ConfirmItem(db, item.Id, 7, allowAll); err != nil {
		t.Fatalf("确认失败：%v", err)
	}

	var rows []checklistAuditLogRow
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("读取 audit_log: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("checklist_confirm 审计行数 = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.Event != "checklist_confirm" || row.UserId != 7 || row.ObjectType != "checklist_item" || row.ObjectId != item.Id {
		t.Errorf("清单审计定位字段 = %+v", row)
	}
	if row.OldValue != `"已收集"` || row.NewValue != `"已确认"` {
		t.Errorf("清单审计 old/new = %q/%q, want 已收集/已确认的 JSON 字符串", row.OldValue, row.NewValue)
	}
}
