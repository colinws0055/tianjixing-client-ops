package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/project/apis"
	"tianjixing/client-ops/app/project/models"
	dto "tianjixing/client-ops/app/project/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerProjectRouter)
}

// registerProjectRouter 项目管理。新建、编辑、状态流转、详情走自定义 handler（新建挂清单钩子、流转走状态机）。
//
// 状态只能经 PUT /project/status 流转，编辑接口不接受 status。
func registerProjectRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/project").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.Project, dto.ProjectSearch]())
		r.GET("/:id", actions.PermissionAction(), apis.GetProject)
		r.POST("", apis.CreateProject)
		r.PUT("", actions.PermissionAction(), apis.UpdateProject)
		r.PUT("/status", actions.PermissionAction(), apis.ChangeProjectStatus)
		r.DELETE("", actions.PermissionAction(), actions.Delete[models.Project, dto.ProjectById]())
	}
}
