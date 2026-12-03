package models

import "tianjixing/client-ops/common/models"

// AuditLog 敏感操作审计（PRD F20）：记录操作人、对象及前值/后值 JSON。
// UserId 只记内部用户；客户操作固定为 0。审计不承载业务归属，故无 ControlBy。
type AuditLog struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	UserId     int    `json:"userId" gorm:"index;comment:操作人内部用户ID，客户操作记0"`
	Event      string `json:"event" gorm:"size:64;index;comment:事件"`
	ObjectType string `json:"objectType" gorm:"size:32;comment:对象类型"`
	ObjectId   int    `json:"objectId" gorm:"index;comment:对象ID"`
	OldValue   string `json:"oldValue" gorm:"size:1024;comment:前值JSON"`
	NewValue   string `json:"newValue" gorm:"size:1024;comment:后值JSON"`
	models.ModelTime
}

func (*AuditLog) TableName() string { return "audit_log" }

func (e *AuditLog) GetId() interface{} { return e.Id }
