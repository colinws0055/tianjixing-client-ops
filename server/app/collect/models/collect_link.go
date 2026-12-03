package models

import (
	"time"

	"tianjixing/client-ops/common/models"
)

// 收集链接状态（F10 外发通道）。
const (
	LinkStatusEnabled = 1 // 启用：凭码可验证、可上传
	LinkStatusRevoked = 2 // 已撤销：对外视同失效
)

// CollectLink 外发凭码收集链接（PRD F10 外发通道）：把一个项目的交付
// 清单以 8 位凭码的形式外发给客户，凭码即访问凭证——公开接口不认人、
// 只认证。撤销与过期都只改状态/看时间，不删行（审计留痕）。
type CollectLink struct {
	Id        int       `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	ProjectId int       `json:"projectId" gorm:"index;comment:项目ID"`
	Code      string    `json:"code" gorm:"size:8;uniqueIndex;comment:凭码"`
	ExpireAt  time.Time `json:"expireAt" gorm:"comment:失效时间"`
	Status    int       `json:"status" gorm:"default:1;comment:状态：1 启用 2 已撤销"`
	models.ControlBy
	models.ModelTime
}

func (*CollectLink) TableName() string {
	return "collect_link"
}

func (e *CollectLink) GetId() interface{} {
	return e.Id
}

func (e *CollectLink) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *CollectLink) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
