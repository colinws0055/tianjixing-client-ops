package apis

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/collect/models"
	"tianjixing/client-ops/app/collect/service"
	dto "tianjixing/client-ops/app/collect/service/dto"
	projectmodels "tianjixing/client-ops/app/project/models"
	"tianjixing/client-ops/common/actions"
)

// AddCollectLink 创建外发收集链接（内部管理侧）。
//
//	POST /api/v1/collect-link  body {projectId, days?}
//
// days 缺省 14、范围 1–90；凭码服务端生成。落库前以 project 表数据权限
// scope 校验目标项目归属（与清单补项同口径），项目不存在或数据范围外
// 404，不产生孤儿链接。回执为完整链接行（含 code 与 expireAt，前端据此
// 拼收集页地址）。权限标识 collect:link:add。
func AddCollectLink(c *gin.Context) {
	var req dto.CollectLinkCreate
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	if req.Days != 0 && (req.Days < service.MinExpireDays || req.Days > service.MaxExpireDays) {
		response.Error(c, http.StatusUnprocessableEntity, nil,
			"days 取值范围 1–90（缺省 14）")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	projectScope := actions.Permission((&projectmodels.Project{}).TableName(), actions.GetPermissionFromContext(c))
	var p projectmodels.Project
	if err := db.Scopes(projectScope).Where("project_id = ?", req.ProjectId).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusNotFound, err, "项目不存在或无权操作")
			return
		}
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	link, err := service.CreateLink(db.WithContext(c.Request.Context()),
		req.ProjectId, req.Days, user.GetUserId(c), service.GenerateCode)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "创建失败")
		return
	}
	response.OK(c, link, "创建成功")
}

// RevokeCollectLink 撤销外发收集链接（内部管理侧）。
//
//	PUT /api/v1/collect-link/revoke  body {id}
//
// 仅启用中的链接可撤销（置 Status=已撤销）；已撤销或不存在 404。
// 数据权限与列表接口同 scope。权限标识 collect:link:revoke。
func RevokeCollectLink(c *gin.Context) {
	var req dto.CollectLinkRevoke
	if err := req.Bind(c); err != nil || req.Id <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "id 必填且须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.CollectLink{}).TableName(), actions.GetPermissionFromContext(c))
	err = service.RevokeLink(db.WithContext(c.Request.Context()), req.Id, user.GetUserId(c), scope)
	if errors.Is(err, service.ErrLinkNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "撤销失败")
		return
	}
	response.OK(c, req.Id, "撤销成功")
}
