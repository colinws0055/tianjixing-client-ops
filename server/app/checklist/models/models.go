package models

import (
	"tianjixing/client-ops/common/models"
)

// ChecklistTemplateItem 清单模板项，按形态（web/miniapp/cloud）给出建项目时的默认项。
// 种子数据来自 PRD 附录 A，由迁移 1786700014000 写入。
type ChecklistTemplateItem struct {
	Id       int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	Form     string `json:"form" gorm:"size:16;index;comment:形态"`
	ItemName string `json:"itemName" gorm:"size:255;comment:项名"`
	Sort     int    `json:"sort" gorm:"default:0;comment:排序"`
	models.ControlBy
	models.ModelTime
}

func (*ChecklistTemplateItem) TableName() string {
	return "checklist_template_item"
}

func (e *ChecklistTemplateItem) GetId() interface{} {
	return e.Id
}

func (e *ChecklistTemplateItem) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *ChecklistTemplateItem) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}

// 清单项收集状态三态（F9）：未收集 → 已收集 → 已确认。
// 「已收集」由收集动作（内部代录 / 外发凭码收集）置入；
// 「已确认」只能经确认接口从「已收集」流转，见 app/checklist/service/status.go。
const (
	StatusPending   = "未收集"
	StatusCollected = "已收集"
	StatusConfirmed = "已确认"
)

// ChecklistItem 项目交付清单项，由建项目时按勾选形态展开生成，是生成物而非业务档案。
type ChecklistItem struct {
	Id        int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	ProjectId int    `json:"projectId" gorm:"index;comment:项目ID"`
	ItemName  string `json:"itemName" gorm:"size:255;comment:项名"`
	Form      string `json:"form" gorm:"size:16;comment:来源形态"`
	Sort      int    `json:"sort" gorm:"default:0;comment:排序"`
	// Status 列由迁移 1786700021000 加入（NOT NULL DEFAULT '未收集'，存量行回填默认值）。
	// 生成路径（Expand/GenerateForProject/AddItem）显式置值，不依赖列默认值。
	Status string `json:"status" gorm:"size:16;not null;default:'未收集';index;comment:收集状态"`
	models.ControlBy
	models.ModelTime
}

func (*ChecklistItem) TableName() string {
	return "checklist_item"
}

func (e *ChecklistItem) GetId() interface{} {
	return e.Id
}

func (e *ChecklistItem) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *ChecklistItem) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
