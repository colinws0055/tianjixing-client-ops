package apis

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/checklist/service"
	dto "tianjixing/client-ops/app/checklist/service/dto"
	projectmodels "tianjixing/client-ops/app/project/models"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/config"
)

// AddChecklistItem 手工补一项清单（初始「未收集」）。
// 落库前经 AddItem 以 project 表 scope 校验目标项目归属：
// 项目不存在或数据范围外返回 404，不产生孤儿清单行。
func AddChecklistItem(c *gin.Context) {
	var req dto.ItemControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	m, err := req.ToModel()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	projectScope := actions.Permission((&projectmodels.Project{}).TableName(), actions.GetPermissionFromContext(c))
	err = service.AddItem(db.WithContext(c.Request.Context()), m, user.GetUserId(c), projectScope)
	if errors.Is(err, service.ErrProjectNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "新增失败")
		return
	}
	response.OK(c, m.Id, "新增成功")
}

// UpdateChecklistItem 编辑清单项：仅项名与排序，status 一律走确认接口。
func UpdateChecklistItem(c *gin.Context) {
	var req dto.ItemEditControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	m, err := req.ToModel()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.ChecklistItem{}).TableName(), actions.GetPermissionFromContext(c))
	err = service.UpdateItem(db.WithContext(c.Request.Context()), m, user.GetUserId(c), scope)
	if errors.Is(err, service.ErrItemNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "更新失败")
		return
	}
	response.OK(c, m.Id, "更新成功")
}

// DeleteChecklistItem 物理删除清单项，连带清理其素材记录（material_file）
// 与 uploads/ 下的落盘文件（提交后清理，删失败仅记日志）。
func DeleteChecklistItem(c *gin.Context) {
	var req dto.ItemById
	if err := req.Bind(c); err != nil || req.Id <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "id 必填且须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.ChecklistItem{}).TableName(), actions.GetPermissionFromContext(c))
	err = service.DeleteItem(db.WithContext(c.Request.Context()), req.Id, scope, config.ExtConfig.Upload.Root())
	if errors.Is(err, service.ErrItemNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "删除失败")
		return
	}
	response.OK(c, req.Id, "删除成功")
}

// ConfirmChecklistItem 确认清单项（仅「已收集」→「已确认」，其他状态 422）。
func ConfirmChecklistItem(c *gin.Context) {
	var req dto.ItemById
	if err := req.Bind(c); err != nil || req.Id <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "id 必填且须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.ChecklistItem{}).TableName(), actions.GetPermissionFromContext(c))
	err = service.ConfirmItem(db.WithContext(c.Request.Context()), req.Id, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrItemNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrInvalidStatus):
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "确认失败")
	default:
		response.OK(c, req.Id, "清单项已确认")
	}
}
