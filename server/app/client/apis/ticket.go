package apis

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	projectmodels "tianjixing/client-ops/app/project/models"
	ticketmodels "tianjixing/client-ops/app/ticket/models"
	ticketservice "tianjixing/client-ops/app/ticket/service"
)

type clientTicketCreateRequest struct {
	Title     string `json:"title"`
	Content   string `json:"content"`
	ProjectId int    `json:"projectId"`
}

type clientTicketCommentRequest struct {
	Content string `json:"content"`
}

// clientTicketRow 客户工单列表行与详情主体共用的窄 DTO（F19 客户接口
// 契约）：只含小程序两页实际读取的字段——assignee/createBy/updateBy/
// customerId 等内部命名空间字段一律不下发（归属过滤由 CustomerScope
// 保证）。内部后台仍用 models.Ticket 全量形状，互不影响。
type clientTicketRow struct {
	Id        int       `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Status    string    `json:"status"`
	Channel   string    `json:"channel"`
	ProjectId int       `json:"projectId"`
	CreatedAt time.Time `json:"createdAt"`
}

// clientTicketCommentRow 客户时间线评论行（F19 客户契约）：id 供列表
// key，authorType 是客户视角唯一需要的作者信息；authorId 不下发——
// 内部工程师评论的 authorId 是内部用户 ID，客户视角无展示用途。
type clientTicketCommentRow struct {
	Id         int       `json:"id"`
	AuthorType string    `json:"authorType"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"createdAt"`
}

// CreateTicket 客户提交工单：归属与作者只取可信 claims，通道固定 miniapp。
func CreateTicket(c *gin.Context) {
	var req clientTicketCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": http.StatusUnprocessableEntity, "msg": "参数验证失败"})
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Content = strings.TrimSpace(req.Content)
	if req.Title == "" || req.Content == "" || req.ProjectId < 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": http.StatusUnprocessableEntity, "msg": "标题与问题描述必填，projectId 不得为负数"})
		return
	}
	if utf8.RuneCountInString(req.Title) > 255 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": http.StatusUnprocessableEntity, "msg": "标题过长"})
		return
	}
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	if req.ProjectId > 0 {
		// 项目模型查询自动附带 deleted_at = 0；他人项目、已删除项目与不存在
		// 项目统一按不存在处理，不泄露对方项目的存在性。
		var project projectmodels.Project
		err := db.Select("project_id").Where("project_id = ? AND customer_id = ?", req.ProjectId, claims.CustomerID).First(&project).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": errProjectNotFound.Error()})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
			return
		}
	}
	ticket := ticketmodels.Ticket{
		CustomerId: int(claims.CustomerID),
		ProjectId:  req.ProjectId,
		Title:      req.Title,
		Content:    req.Content,
		Channel:    ticketmodels.ChannelMiniapp,
	}
	if err := ticketservice.CreateTicket(db, &ticket, int(claims.ContactID)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "创建失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "id": ticket.Id, "msg": "提交成功"})
}

// ListTickets 仅列出当前客户名下工单。
func ListTickets(c *gin.Context) {
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	list, err := ticketservice.ListTickets(db, ticketservice.CustomerScope(int(claims.CustomerID)))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}
	rows := make([]clientTicketRow, 0, len(list))
	for _, t := range list {
		rows = append(rows, clientTicketRow{
			Id:        t.Id,
			Title:     t.Title,
			Content:   t.Content,
			Status:    t.Status,
			Channel:   t.Channel,
			ProjectId: t.ProjectId,
			CreatedAt: t.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "list": rows})
}

// GetTicket 当前客户工单详情与时间线；越权与不存在统一 404 同文案。
func GetTicket(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "id 必须为正整数"})
		return
	}
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	detail, err := ticketservice.GetTicket(db, id, ticketservice.CustomerScope(int(claims.CustomerID)))
	switch {
	case errors.Is(err, ticketservice.ErrTicketNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": ticketservice.ErrTicketNotFound.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
	default:
		ticket := clientTicketRow{
			Id:        detail.Ticket.Id,
			Title:     detail.Ticket.Title,
			Content:   detail.Ticket.Content,
			Status:    detail.Ticket.Status,
			Channel:   detail.Ticket.Channel,
			ProjectId: detail.Ticket.ProjectId,
			CreatedAt: detail.Ticket.CreatedAt,
		}
		comments := make([]clientTicketCommentRow, 0, len(detail.Comments))
		for _, cm := range detail.Comments {
			comments = append(comments, clientTicketCommentRow{
				Id:         cm.Id,
				AuthorType: cm.AuthorType,
				Content:    cm.Content,
				CreatedAt:  cm.CreatedAt,
			})
		}
		c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "ticket": ticket, "comments": comments})
	}
}

// AddTicketComment 客户追加评论；已关闭工单返回 422，不产生提醒。
func AddTicketComment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "id 必须为正整数"})
		return
	}
	var req clientTicketCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": http.StatusUnprocessableEntity, "msg": "评论内容必填"})
		return
	}
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	comment := ticketmodels.TicketComment{
		AuthorType: ticketmodels.AuthorCustomer,
		AuthorId:   int(claims.ContactID),
		Content:    strings.TrimSpace(req.Content),
	}
	err = ticketservice.AddComment(db, id, &comment, ticketservice.CustomerScope(int(claims.CustomerID)))
	switch {
	case errors.Is(err, ticketservice.ErrTicketNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": ticketservice.ErrTicketNotFound.Error()})
	case errors.Is(err, ticketservice.ErrTicketClosed):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": http.StatusUnprocessableEntity, "msg": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "评论失败"})
	default:
		c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "id": comment.Id, "msg": "评论成功"})
	}
}
