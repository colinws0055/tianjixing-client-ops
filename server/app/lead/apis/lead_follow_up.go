package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/lead/models"
	"tianjixing/client-ops/app/lead/service"
	"tianjixing/client-ops/common/actions"
)

// LeadFollowUpReq 跟进记录查询参数。
type LeadFollowUpReq struct {
	LeadId int `form:"leadId" binding:"required"`
}

// LeadFollowUpList 查询某线索的跟进时间线（只读，按创建时间升序）。
func LeadFollowUpList(c *gin.Context) {
	var req LeadFollowUpReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.Lead{}).TableName(), actions.GetPermissionFromContext(c))
	list, err := service.ListFollowUps(db.WithContext(c.Request.Context()), req.LeadId, scope)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	response.OK(c, list, "查询成功")
}
