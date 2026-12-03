package models

import "tianjixing/client-ops/common/models"

// 工单来源通道、状态与评论作者类型（F19）。
const (
	ChannelMiniapp  = "miniapp"
	ChannelInternal = "internal"

	StatusPending    = "待处理"
	StatusProcessing = "处理中"
	StatusClosed     = "已关闭"

	AuthorInternal = "internal"
	AuthorCustomer = "customer"
)

// Ticket 简单工单：直接归属客户，可选关联项目；状态只能相邻前进。
type Ticket struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	CustomerId int    `json:"customerId" gorm:"index;comment:客户ID"`
	ProjectId  int    `json:"projectId" gorm:"default:0;comment:关联项目ID，0为不关联"`
	Title      string `json:"title" gorm:"size:255;comment:标题"`
	Content    string `json:"content" gorm:"type:text;comment:问题描述"`
	Channel    string `json:"channel" gorm:"size:16;comment:来源:miniapp/internal"`
	Status     string `json:"status" gorm:"size:16;not null;default:'待处理';index;comment:状态:待处理/处理中/已关闭"`
	Assignee   int    `json:"assignee" gorm:"default:0;comment:指派人，内部用户ID，0为未指派"`
	models.ControlBy
	models.ModelTime
}

func (*Ticket) TableName() string { return "ticket" }

func (e *Ticket) GetId() interface{} { return e.Id }

func (e *Ticket) SetCreateBy(createBy int) { e.CreateBy = createBy }

func (e *Ticket) SetUpdateBy(updateBy int) { e.UpdateBy = updateBy }

// TicketComment 工单时间线评论；AuthorId 的含义由 AuthorType 解释。
type TicketComment struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement;comment:编码"`
	TicketId   int    `json:"ticketId" gorm:"index;comment:工单ID"`
	AuthorType string `json:"authorType" gorm:"size:8;comment:作者类型:internal/customer"`
	AuthorId   int    `json:"authorId" gorm:"comment:内部用户ID或客户联系人ID"`
	Content    string `json:"content" gorm:"type:text;comment:评论内容"`
	models.ControlBy
	models.ModelTime
}

func (*TicketComment) TableName() string { return "ticket_comment" }

func (e *TicketComment) GetId() interface{} { return e.Id }

func (e *TicketComment) SetCreateBy(createBy int) { e.CreateBy = createBy }

func (e *TicketComment) SetUpdateBy(updateBy int) { e.UpdateBy = updateBy }
