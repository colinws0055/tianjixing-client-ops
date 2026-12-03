package models

import (
	"tianjixing/client-ops/common/models"
)

// 上传通道（PRD §5）：决定 UploaderId 的解释方式与鉴权路径。
const (
	ChannelMiniapp  = "miniapp"  // 小程序端，客户联系人上传
	ChannelCollect  = "collect"  // 外发凭码收集页，凭码会话上传
	ChannelInternal = "internal" // 内部后台，员工上传
)

// MaterialFile 资料文件（PRD F10）：交付清单项已上传文件的元数据记录。
//
// 磁盘文件由 app/upload/service.Save 落盘：文件名一律 UUID 重命名，
// 原始文件名只进本表（OriginalName），不接触文件系统；磁盘上只有
// StoredName（UUID+扩展名），路径穿越与重名覆盖在存储层被排除。
type MaterialFile struct {
	Id              int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	ChecklistItemId int    `json:"checklistItemId" gorm:"index;comment:清单项ID"`
	OriginalName    string `json:"originalName" gorm:"size:255;comment:原始文件名"`
	StoredName      string `json:"storedName" gorm:"size:64;comment:落盘文件名（UUID+扩展名）"`
	Size            int64  `json:"size" gorm:"comment:文件字节数"`
	// Channel 上传通道，取值见上方常量。
	Channel string `json:"channel" gorm:"size:16;comment:上传通道"`
	// UploaderId 按通道解释：internal 为内部用户 ID；miniapp/collect 为客户联系人 ID。
	UploaderId int `json:"uploaderId" gorm:"comment:上传者ID（按通道解释）"`
	models.ControlBy
	models.ModelTime
}

func (*MaterialFile) TableName() string {
	return "material_file"
}

func (e *MaterialFile) GetId() interface{} {
	return e.Id
}

func (e *MaterialFile) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *MaterialFile) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
