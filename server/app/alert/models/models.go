package models

import "tianjixing/client-ops/common/models"

// 提醒事件类型与规则状态（PRD F16）。R3-2 扫描器直接使用这些常量。
const (
	TypeResourceExpire  = "resource_expire"
	TypeUsageThreshold  = "usage_threshold"
	TypeAkExpire        = "ak_expire"
	TypeAnnualFeeExpire = "annual_fee_expire"

	RuleStatusEnabled  = 1
	RuleStatusDisabled = 2
)

// AlertRule 提醒规则：每类事件一行，Days 为提前量整数 JSON 数组；
// UsageThreshold 仅用量阈值类有效，语义为月成本（元）。
//
// type 唯一索引（uk_alert_rule_type）与「四类事件固定集合」是同一语义的
// 两面：规则行是配置载体而非业务数据，删除一行不会删除事件本身，只会
// 让软删行占据唯一索引、同类型规则无法重建（I4）。因此不提供删除接口，
// 停用某类提醒走 status=2 启停开关。
type AlertRule struct {
	Id             int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	Type           string `json:"type" gorm:"size:32;uniqueIndex:uk_alert_rule_type;comment:事件类型"`
	Days           string `json:"days" gorm:"size:64;comment:提前量JSON数组"`
	UsageThreshold int    `json:"usageThreshold" gorm:"default:0;comment:月成本阈值（元）"`
	Webhook        string `json:"webhook" gorm:"size:255;comment:目标群Webhook"`
	Status         int    `json:"status" gorm:"default:1;comment:状态:1启用 2停用"`
	models.ControlBy
	models.ModelTime
}

func (*AlertRule) TableName() string {
	return "alert_rule"
}

func (e *AlertRule) GetId() interface{} {
	return e.Id
}

func (e *AlertRule) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *AlertRule) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
