package models

import (
	"tianjixing/client-ops/common/models"
)

// 项目状态取值，与 PRD、原型一致。流转规则见 app/project/service/status.go。
const (
	StatusInProgress      = "进行中"
	StatusPendingDelivery = "待交付"
	StatusDelivered       = "已交付"
	StatusMaintenance     = "维护期"
)

// Project 项目。归属客户与合同、勾选最终形态、按状态流转、指定负责人。
//
// CustomerId、ContractId 暂为裸 int，不建数据库外键，与仓库其他表一致；
// 对应的 customer、contract 表分别由 R1-5、R1-6 建立。
type Project struct {
	ProjectId   int    `json:"projectId" gorm:"primaryKey;autoIncrement;comment:编码"`
	ProjectName string `json:"projectName" gorm:"size:255;index;comment:项目名称"`
	CustomerId  int    `json:"customerId" gorm:"index;comment:客户ID，指向 customer 表（R1-5 建）"`
	ContractId  int    `json:"contractId" gorm:"index;comment:合同ID，指向 contract 表（R1-6 建）"`
	Forms       string `json:"forms" gorm:"size:64;comment:最终形态多选，逗号分隔，取值 web/miniapp/cloud"`
	Status      string `json:"status" gorm:"size:16;index;comment:状态"`
	Owner       int    `json:"owner" gorm:"index;comment:负责人，指向 sys_user"`
	models.ControlBy
	models.ModelTime
}

func (*Project) TableName() string {
	return "project"
}

func (e *Project) GetId() interface{} {
	return e.ProjectId
}

func (e *Project) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *Project) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
