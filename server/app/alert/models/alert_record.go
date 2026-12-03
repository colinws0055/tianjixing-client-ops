package models

import (
	"time"

	"tianjixing/client-ops/common/models"
)

// 提醒记录状态：pending 待发送或发送失败，sent 已发送，claimed 已认领，muted 已静默。
const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusClaimed = "claimed"
	StatusMuted   = "muted"
)

// AlertRecord 提醒事件记录。IdemKey 固定为 {type}:{objectId}:{days}，
// 由唯一索引保证同一对象同一档位只落一行；发送失败的 pending 行可在下次扫描重试。
type AlertRecord struct {
	Id         int        `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	RuleId     int        `json:"ruleId" gorm:"comment:提醒规则ID"`
	Type       string     `json:"type" gorm:"size:32;index;comment:事件类型"`
	ObjectId   int        `json:"objectId" gorm:"index;comment:对象ID"`
	ObjectName string     `json:"objectName" gorm:"size:255;comment:对象名称"`
	IdemKey    string     `json:"idemKey" gorm:"size:128;uniqueIndex:uk_alert_record_idem_key;comment:幂等键"`
	Days       int        `json:"days" gorm:"comment:命中档位"`
	// Webhook 目标群推送地址含 key 查询参数，属推送凭据而非展示数据：
	// json:"-" 不随提醒记录列表下发（gorm 不看 json tag，扫描器写入不受影响）。
	Webhook    string     `json:"-" gorm:"size:255;comment:目标群Webhook"`
	Status     string     `json:"status" gorm:"size:16;index;comment:状态:pending/sent/claimed/muted"`
	ClaimedBy  int        `json:"claimedBy" gorm:"comment:认领人"`
	ClaimedAt  *time.Time `json:"claimedAt" gorm:"comment:认领时间"`
	models.ControlBy
	models.ModelTime
}

func (*AlertRecord) TableName() string {
	return "alert_record"
}

func (e *AlertRecord) GetId() interface{} {
	return e.Id
}

func (e *AlertRecord) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *AlertRecord) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
