package models

import (
	"time"

	"tianjixing/client-ops/common/models"
)

// 云账号状态（F12）：1 启用 2 停用。
const (
	AccountStatusEnabled  = 1
	AccountStatusDisabled = 2
)

// CloudAccount 客户云账号（PRD F12）：托管客户的阿里云 AK/SK。
//
// 红线（PRD §5/§7）：AK/SK 必须 AES-GCM 加密落库（AkCipher/SkCipher，
// base64(nonce|ciphertext)），后台展示仅末 4 位（AkTail），任何日志不得
// 出现明文。AkCipher/SkCipher 带 json:"-" 是纵深防御——响应的正常出口是
// 独立的脱敏 DTO（service/dto.AccountItem，物理隔离），即便模型被误直接
// 序列化也不带出密文。
type CloudAccount struct {
	Id         int        `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	CustomerId int        `json:"customerId" gorm:"index;comment:客户ID"`
	Provider   string     `json:"provider" gorm:"size:16;default:aliyun;comment:云厂商"`
	AkTail     string     `json:"akTail" gorm:"size:4;comment:AccessKeyId末4位"`
	AkCipher   string     `json:"-" gorm:"size:512;comment:AK密文base64(nonce|ciphertext)"`
	SkCipher   string     `json:"-" gorm:"size:512;comment:SK密文base64(nonce|ciphertext)"`
	Purpose    string     `json:"purpose" gorm:"size:255;comment:用途"`
	ExpireAt   *time.Time `json:"expireAt" gorm:"comment:到期时间"`
	Status     int        `json:"status" gorm:"default:1;comment:状态:1启用 2停用"`
	models.ControlBy
	models.ModelTime
}

func (*CloudAccount) TableName() string {
	return "cloud_account"
}

func (e *CloudAccount) GetId() interface{} {
	return e.Id
}

func (e *CloudAccount) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *CloudAccount) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
