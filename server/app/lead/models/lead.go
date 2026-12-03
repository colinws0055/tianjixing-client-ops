package models

import (
	"tianjixing/client-ops/common/models"
)

// Lead 线索。手机号格式在 DTO 层校验，此处不重复。
type Lead struct {
	LeadId      int    `json:"leadId" gorm:"primaryKey;autoIncrement;comment:编码"`
	CompanyName string `json:"companyName" gorm:"size:255;index;comment:公司名"`
	Contact     string `json:"contact" gorm:"size:64;comment:联系人"`
	Phone       string `json:"phone" gorm:"size:11;index;comment:手机号"`
	Source      string `json:"source" gorm:"size:64;index;comment:来源渠道"`
	Intention   string `json:"intention" gorm:"size:16;comment:意向等级"`
	Status      string `json:"status" gorm:"size:16;index;comment:状态"`
	MergedInto  int    `json:"mergedInto" gorm:"default:0;index;comment:被并入的主线索"`
	models.ControlBy
	models.ModelTime
}

func (*Lead) TableName() string {
	return "lead"
}

func (e *Lead) GetId() interface{} {
	return e.LeadId
}

func (e *Lead) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *Lead) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}

// LeadFollowUp 跟进记录。只追加：没有更新、删除的入口。
type LeadFollowUp struct {
	FollowUpId int    `json:"followUpId" gorm:"primaryKey;autoIncrement;comment:编码"`
	LeadId     int    `json:"leadId" gorm:"index;comment:线索ID"`
	Content    string `json:"content" gorm:"size:1000;comment:跟进内容"`
	models.ControlBy
	models.ModelTime
}

func (*LeadFollowUp) TableName() string {
	return "lead_follow_up"
}

func (e *LeadFollowUp) GetId() interface{} {
	return e.FollowUpId
}
