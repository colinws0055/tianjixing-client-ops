package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/lead/apis"
	"tianjixing/client-ops/app/lead/models"
	dto "tianjixing/client-ops/app/lead/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerLeadRouter)
}

// registerLeadRouter 线索 CRUD 与跟进记录。
//
// 跟进记录只有新增与查询，没有修改、删除入口（AGENTS 与计划约定：只追加）。
func registerLeadRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/lead").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.Lead, dto.LeadSearch]())
		r.GET("/stats", actions.PermissionAction(), apis.LeadSourceStats)
		r.GET("/import/template", apis.LeadImportTemplate)
		r.POST("/import", actions.PermissionAction(), apis.ImportLeads)
		r.GET("/:id", actions.PermissionAction(), actions.ViewAs[models.Lead, dto.LeadById, dto.LeadControl]())
		r.POST("", actions.PermissionAction(), apis.CreateLead)
		r.POST("/merge", actions.PermissionAction(), apis.MergeLead)
		r.PUT("", actions.PermissionAction(), actions.Update[models.Lead, dto.LeadControl]())
		r.DELETE("", actions.PermissionAction(), actions.Delete[models.Lead, dto.LeadById]())
	}
	f := v1.Group("/lead-follow-up").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		f.GET("", actions.PermissionAction(), apis.LeadFollowUpList)
		f.POST("", actions.Create[models.LeadFollowUp, dto.LeadFollowUpControl]())
	}
}
