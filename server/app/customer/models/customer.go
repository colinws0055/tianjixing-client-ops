package models

import (
	"tianjixing/client-ops/common/models"
)

// Customer 客户主体。行业取值来自 sys_dict 的 industry 字典，由前端下拉选择。
//
// FromLeadId 为来源线索 ID，0 表示手建；由线索转化生成时写入。
type Customer struct {
	CustomerId  int    `json:"customerId" gorm:"primaryKey;autoIncrement;comment:编码"`
	CompanyName string `json:"companyName" gorm:"size:255;index;comment:公司名"`
	Industry    string `json:"industry" gorm:"size:64;comment:行业，取值来自 sys_dict 的 industry 字典"`
	FromLeadId  int    `json:"fromLeadId" gorm:"index;comment:来源线索ID，0 为手建"`
	Remark      string `json:"remark" gorm:"size:255;comment:备注"`
	models.ControlBy
	models.ModelTime
}

func (*Customer) TableName() string {
	return "customer"
}

func (e *Customer) GetId() interface{} {
	return e.CustomerId
}

func (e *Customer) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *Customer) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}

// CustomerContact 客户联系人。手机号在全库范围内唯一（软删除的行不占用），
// 唯一性由业务层校验，并由迁移建立含 deleted_at 的唯一索引兜底。
type CustomerContact struct {
	ContactId   int    `json:"contactId" gorm:"primaryKey;autoIncrement;comment:编码"`
	CustomerId  int    `json:"customerId" gorm:"index;comment:客户ID"`
	ContactName string `json:"contactName" gorm:"size:64;comment:联系人姓名"`
	Phone       string `json:"phone" gorm:"size:11;index;comment:手机号"`
	// WxOpenid 微信小程序 openid（R2-6 登录绑定）。未绑定为 NULL：Go 侧用
	// 指针，零值落库 NULL，多个未绑定行在含 deleted_at 的唯一索引下互不
	// 冲突（NULL 不参与唯一性，同 sys_menu.SeedCode 的处理）；绑定后由登录
	// 编排的条件 UPDATE 守卫写入非空值。列与 (wx_openid, deleted_at) 唯一
	// 索引由迁移 1786700027000 建立，模型 tag 只声明查询用的普通索引。
	WxOpenid *string `json:"wxOpenid,omitempty" gorm:"size:64;index;comment:微信openid，未绑定为NULL"`
	models.ControlBy
	models.ModelTime
}

func (*CustomerContact) TableName() string {
	return "customer_contact"
}

func (e *CustomerContact) GetId() interface{} {
	return e.ContactId
}

func (e *CustomerContact) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *CustomerContact) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}

// CustomerTimeline 客户时间线，记录档案的操作留痕。
// R1 仅写入线索转化事件；后续跟进记录进 R2+，届时在此表扩展。
type CustomerTimeline struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	CustomerId int    `json:"customerId" gorm:"index;comment:客户ID"`
	Event      string `json:"event" gorm:"size:255;comment:事件描述"`
	models.ControlBy
	models.ModelTime
}

func (*CustomerTimeline) TableName() string {
	return "customer_timeline"
}

func (e *CustomerTimeline) GetId() interface{} {
	return e.Id
}

func (e *CustomerTimeline) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *CustomerTimeline) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
