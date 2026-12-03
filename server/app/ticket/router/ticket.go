package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/ticket/apis"
	"tianjixing/client-ops/app/ticket/models"
	"tianjixing/client-ops/app/ticket/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerTicketRouter)
}

// registerTicketRouter 内部工单接口：六接口 + 内部备注（I5）。
// 权限标识 ticket:ticket:list|query|add|edit|status|assign|comment；
// 菜单/API 种子由 R3-M 写入，comment 的授权在 1786700061000 补齐。
func registerTicketRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	api := apis.Ticket{}
	r := v1.Group("/ticket").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole()).Use(actions.PermissionAction())
	{
		r.GET("", actions.Index[models.Ticket, dto.TicketSearch]())
		r.GET("/:id", api.Get)
		r.POST("", api.Create)
		r.PUT("", actions.Update[models.Ticket, dto.TicketEdit]())
		r.PUT("/status", api.ChangeStatus)
		r.PUT("/assign", api.Assign)
		r.POST("/:id/comment", api.Comment)
	}
}
