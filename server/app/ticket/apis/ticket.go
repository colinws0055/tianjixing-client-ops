package apis

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"

	"tianjixing/client-ops/app/ticket/models"
	"tianjixing/client-ops/app/ticket/service"
	"tianjixing/client-ops/app/ticket/service/dto"
	"tianjixing/client-ops/common/actions"
	api "tianjixing/client-ops/common/apis"
)

// Ticket 内部工单自定义 handler；列表与编辑由通用 Action 承担。
type Ticket struct {
	api.Api
}

// Create 内部代建工单。
// @Summary 内部代建工单
// @Tags 工单
// @Success 200 {object} response.Response
// @Router /api/v1/ticket [post]
// @Security Bearer
func (e Ticket) Create(c *gin.Context) {
	var req dto.TicketCreate
	if err := e.MakeContext(c).MakeOrm().Bind(&req).Errors; err != nil {
		e.Error(http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	ticket, err := req.ToModel()
	if err != nil {
		e.Error(http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	if err := service.CreateTicket(e.Orm.WithContext(c.Request.Context()), ticket, user.GetUserId(c)); err != nil {
		e.Logger.Error(err)
		e.Error(http.StatusInternalServerError, err, "创建失败")
		return
	}
	e.OK(ticket.Id, "创建成功")
}

// Get 工单详情，含升序时间线。
// @Summary 工单详情
// @Tags 工单
// @Success 200 {object} response.Response
// @Router /api/v1/ticket/{id} [get]
// @Security Bearer
func (e Ticket) Get(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		e.MakeContext(c)
		e.Error(http.StatusBadRequest, err, "id 必须为正整数")
		return
	}
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Error(http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.Ticket{}).TableName(), actions.GetPermissionFromContext(c))
	detail, err := service.GetTicket(e.Orm.WithContext(c.Request.Context()), id, scope)
	switch {
	case errors.Is(err, service.ErrTicketNotFound):
		e.Error(http.StatusNotFound, err, err.Error())
	case err != nil:
		e.Logger.Error(err)
		e.Error(http.StatusInternalServerError, err, "查询失败")
	default:
		e.OK(detail, "查询成功")
	}
}

// ChangeStatus 工单状态只前进流转。
// @Summary 工单状态流转
// @Tags 工单
// @Success 200 {object} response.Response
// @Router /api/v1/ticket/status [put]
// @Security Bearer
func (e Ticket) ChangeStatus(c *gin.Context) {
	var req dto.TicketStatusControl
	if err := e.MakeContext(c).MakeOrm().Bind(&req).Errors; err != nil {
		e.Error(http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	if req.Id <= 0 {
		e.Error(http.StatusUnprocessableEntity, nil, "id 必填且须为正整数")
		return
	}
	scope := actions.Permission((&models.Ticket{}).TableName(), actions.GetPermissionFromContext(c))
	err := service.Transition(e.Orm.WithContext(c.Request.Context()), req.Id, req.Status, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrTicketNotFound):
		e.Error(http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrIllegalTransition):
		e.Error(http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		e.Logger.Error(err)
		e.Error(http.StatusInternalServerError, err, "状态流转失败")
	default:
		e.OK(req.Status, "状态已更新")
	}
}

// Assign 指派工单给内部用户。
// @Summary 指派工单
// @Tags 工单
// @Success 200 {object} response.Response
// @Router /api/v1/ticket/assign [put]
// @Security Bearer
func (e Ticket) Assign(c *gin.Context) {
	var req dto.TicketAssignControl
	if err := e.MakeContext(c).MakeOrm().Bind(&req).Errors; err != nil {
		e.Error(http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	if req.Id <= 0 || req.Assignee < 0 {
		e.Error(http.StatusUnprocessableEntity, nil, "id 须为正整数，assignee 不得为负数")
		return
	}
	scope := actions.Permission((&models.Ticket{}).TableName(), actions.GetPermissionFromContext(c))
	err := service.Assign(e.Orm.WithContext(c.Request.Context()), req.Id, req.Assignee, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrTicketNotFound):
		e.Error(http.StatusNotFound, err, err.Error())
	case err != nil:
		e.Logger.Error(err)
		e.Error(http.StatusInternalServerError, err, "指派失败")
	default:
		e.OK(req.Id, "指派成功")
	}
}

// Comment 内部备注：时间线追加 internal 作者评论（I5）。
// @Summary 工单内部备注
// @Tags 工单
// @Accept json
// @Param content body string true "评论内容"
// @Success 200 {object} response.Response
// @Router /api/v1/ticket/{id}/comment [post]
// @Security Bearer
func (e Ticket) Comment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		e.MakeContext(c)
		e.Error(http.StatusBadRequest, err, "id 必须为正整数")
		return
	}
	var req dto.TicketCommentCreate
	if err := e.MakeContext(c).MakeOrm().Bind(&req).Errors; err != nil {
		e.Error(http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	if err := req.Validate(); err != nil {
		e.Error(http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	authorId := user.GetUserId(c)
	comment := models.TicketComment{
		AuthorType: models.AuthorInternal,
		AuthorId:   authorId,
		Content:    strings.TrimSpace(req.Content),
	}
	scope := actions.Permission((&models.Ticket{}).TableName(), actions.GetPermissionFromContext(c))
	err = service.AddComment(e.Orm.WithContext(c.Request.Context()), id, &comment, scope)
	switch {
	case errors.Is(err, service.ErrTicketNotFound):
		e.Error(http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrTicketClosed):
		e.Error(http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		e.Logger.Error(err)
		e.Error(http.StatusInternalServerError, err, "评论失败")
	default:
		e.OK(comment.Id, "评论成功")
	}
}
