package models

import (
	"time"

	"tianjixing/client-ops/common/models"
)

// CloudResource 云资源（PRD F13）：定时同步任务从云厂商拉取的资源清单。
//
// 唯一键 (account_id, instance_id)：同一云账号下同实例多次同步只落一行，
// 同步按此键 upsert。红线（PRD §5）：CostPrice 是成本价，只允许出现在
// 内部模型/接口；客户接口（/api/client/*）用独立 DTO，永不带本模型。
// SalePrice 默认 0，由 R2-11 在后台手工设置——同步 upsert 不更新该列，
// 已手工设置的售价不会被同步覆盖。
//
// 软删与唯一键的交互：软删行仍占据 (account_id, instance_id) 唯一键，
// 再次同步会命中冲突走更新（数据刷新但行保持软删不可见）。删除语义
// 已由 R2-11 裁决为软删（ModelTime 常规毫秒标记）：接受旧软删行残留，
// 不做物理清理。
type CloudResource struct {
	Id         int        `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	AccountId  int        `json:"accountId" gorm:"index;uniqueIndex:uk_cloud_resource_account_instance,priority:1;comment:云账号ID"`
	Provider   string     `json:"provider" gorm:"size:16;comment:云厂商"`
	Type       string     `json:"type" gorm:"size:16;comment:资源类型:ecs/domain/cert/oss"`
	InstanceId string     `json:"instanceId" gorm:"size:128;uniqueIndex:uk_cloud_resource_account_instance,priority:2;comment:实例ID"`
	Name       string     `json:"name" gorm:"size:255;comment:名称"`
	Region     string     `json:"region" gorm:"size:64;comment:地域"`
	Spec       string     `json:"spec" gorm:"size:255;comment:规格"`
	ExpireAt   *time.Time `json:"expireAt" gorm:"comment:到期时间"`
	CostPrice  float64    `json:"costPrice" gorm:"comment:成本价"`
	SalePrice  float64    `json:"salePrice" gorm:"default:0;comment:售价,后台手工设置"`
	models.ControlBy
	models.ModelTime
}

func (*CloudResource) TableName() string {
	return "cloud_resource"
}

func (e *CloudResource) GetId() interface{} {
	return e.Id
}

func (e *CloudResource) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *CloudResource) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
