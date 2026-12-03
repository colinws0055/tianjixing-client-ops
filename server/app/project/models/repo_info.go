package models

import (
	"tianjixing/client-ops/common/models"
)

// RepoInfo 项目代码仓库登记：仓库地址、分支与备注，详情页一键复制。
//
// ProjectId 为裸 int，不建数据库外键，与 Project 的 CustomerId、ContractId 一致；
// 后端不校验 projectId 是否存在，由前端从项目详情进入时保证。
type RepoInfo struct {
	RepoId    int    `json:"repoId" gorm:"primaryKey;autoIncrement;comment:编码"`
	ProjectId int    `json:"projectId" gorm:"index;comment:项目ID，指向 project 表"`
	RepoUrl   string `json:"repoUrl" gorm:"size:512;comment:仓库地址"`
	Branch    string `json:"branch" gorm:"size:128;comment:分支"`
	Remark    string `json:"remark" gorm:"size:255;comment:备注"`
	models.ControlBy
	models.ModelTime
}

func (*RepoInfo) TableName() string {
	return "repo_info"
}

func (e *RepoInfo) GetId() interface{} {
	return e.RepoId
}

func (e *RepoInfo) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *RepoInfo) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
