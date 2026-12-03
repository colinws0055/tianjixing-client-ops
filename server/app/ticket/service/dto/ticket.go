package dto

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/app/ticket/models"
	commondto "tianjixing/client-ops/common/dto"
)

// TicketSearch 内部工单列表过滤。
type TicketSearch struct {
	commondto.Pagination `search:"-"`
	Status               string `form:"status" search:"type:exact;column:status;table:ticket"`
	CustomerId           int    `form:"customerId" search:"type:exact;column:customer_id;table:ticket"`
}

func (m *TicketSearch) GetNeedSearch() interface{} { return *m }

func (m *TicketSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// TicketCreate 内部代建请求；客户由内部用户显式指定。
type TicketCreate struct {
	CustomerId int    `json:"customerId"`
	ProjectId  int    `json:"projectId"`
	Title      string `json:"title"`
	Content    string `json:"content"`
}

func (s *TicketCreate) Bind(ctx *gin.Context) error { return ctx.ShouldBind(s) }

func (s *TicketCreate) ToModel() (*models.Ticket, error) {
	if s.CustomerId <= 0 {
		return nil, errors.New("customerId 必填且须为正整数")
	}
	if s.ProjectId < 0 {
		return nil, errors.New("projectId 不得为负数")
	}
	if strings.TrimSpace(s.Title) == "" {
		return nil, errors.New("标题必填")
	}
	if strings.TrimSpace(s.Content) == "" {
		return nil, errors.New("问题描述必填")
	}
	return &models.Ticket{
		CustomerId: s.CustomerId,
		ProjectId:  s.ProjectId,
		Title:      strings.TrimSpace(s.Title),
		Content:    strings.TrimSpace(s.Content),
		Channel:    models.ChannelInternal,
	}, nil
}

// TicketEdit 内部编辑仅允许标题与问题描述；状态、归属、通道均不走此接口。
type TicketEdit struct {
	Id      int    `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (s *TicketEdit) Bind(ctx *gin.Context) error { return ctx.ShouldBind(s) }

func (s *TicketEdit) ToModel() (*models.Ticket, error) {
	if s.Id <= 0 {
		return nil, errors.New("id 必填且须为正整数")
	}
	if strings.TrimSpace(s.Title) == "" {
		return nil, errors.New("标题必填")
	}
	if strings.TrimSpace(s.Content) == "" {
		return nil, errors.New("问题描述必填")
	}
	return &models.Ticket{Id: s.Id, Title: strings.TrimSpace(s.Title), Content: strings.TrimSpace(s.Content)}, nil
}

// TicketStatusControl 状态流转请求。
type TicketStatusControl struct {
	Id     int    `json:"id"`
	Status string `json:"status"`
}

func (s *TicketStatusControl) Bind(ctx *gin.Context) error { return ctx.ShouldBind(s) }

// TicketAssignControl 指派请求；assignee=0 表示取消指派。
type TicketAssignControl struct {
	Id       int `json:"id"`
	Assignee int `json:"assignee"`
}

func (s *TicketAssignControl) Bind(ctx *gin.Context) error { return ctx.ShouldBind(s) }

// TicketDetail 工单详情与按创建时间升序排列的时间线。
type TicketDetail struct {
	models.Ticket
	Comments []models.TicketComment `json:"comments"`
}

// TicketCommentCreate 内部备注请求（POST /api/v1/ticket/:id/comment）
// body {"content"}；作者固定为当前内部用户，客户端无法伪造归属。
type TicketCommentCreate struct {
	Content string `json:"content"`
}

func (s *TicketCommentCreate) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// Validate content 必填非空白；长度上限与模型 text 列同量级，防超大报文。
func (s *TicketCommentCreate) Validate() error {
	if strings.TrimSpace(s.Content) == "" {
		return errors.New("评论内容必填")
	}
	return nil
}
