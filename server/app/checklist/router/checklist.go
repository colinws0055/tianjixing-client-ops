package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/checklist/apis"
	"tianjixing/client-ops/app/checklist/models"
	dto "tianjixing/client-ops/app/checklist/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerChecklistRouter, registerChecklistTemplateRouter)
}

// registerChecklistRouter 交付清单查询与维护（F9）与内部代录上传（F10）。
//
// GET 只读列表（projectId 必填，缺失或非法返回 400）；POST/PUT/DELETE 为手工
// 增删改（PRD §6.2「可增删改，模板为准」）；PUT /confirm 为确认
// （仅「已收集」→「已确认」）；POST /:id/file 为内部代录上传
// （multipart 字段 file，归档后清单项置「已收集」）。
// 写接口与列表同一数据权限 scope：数据范围外的清单项视同不存在；
// POST 以 project 表 scope 校验目标项目归属。
// 权限标识 checklist:item:list|confirm|add|edit|del|upload，对应 sys_menu/sys_api
// 种子统一在 R2-M 写入；种子就位前 Casbin 未授权返回 403 属预期。
func registerChecklistRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/checklist-item").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", apis.RequireProjectId(), actions.PermissionAction(), actions.Index[models.ChecklistItem, dto.ChecklistItemSearch]())
		r.POST("", actions.PermissionAction(), apis.AddChecklistItem)
		r.PUT("", actions.PermissionAction(), apis.UpdateChecklistItem)
		r.DELETE("", actions.PermissionAction(), apis.DeleteChecklistItem)
		r.PUT("/confirm", actions.PermissionAction(), apis.ConfirmChecklistItem)
		r.POST("/:id/file", actions.PermissionAction(), apis.UploadChecklistItemFile)
	}
}

// registerChecklistTemplateRouter 清单模板项 CRUD（F8）。
//
// 模板是建项目时清单生成的数据来源（service.Expand 读 checklist_template_item），
// 修改模板只影响之后新生成的项目，已生成项目的清单项不变。
// 权限标识 checklist:template:list|add|edit|del，对应 sys_menu/sys_api 种子
// 统一在 R2-M 写入；种子就位前 Casbin 未授权返回 403 属预期。
func registerChecklistTemplateRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/checklist-template").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.ChecklistTemplateItem, dto.TemplateSearch]())
		r.POST("", actions.Create[models.ChecklistTemplateItem, dto.TemplateControl]())
		r.PUT("", actions.PermissionAction(), actions.Update[models.ChecklistTemplateItem, dto.TemplateControl]())
		r.DELETE("", actions.PermissionAction(), actions.Delete[models.ChecklistTemplateItem, dto.TemplateById]())
	}
}
