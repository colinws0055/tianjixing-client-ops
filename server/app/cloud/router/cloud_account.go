package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/cloud/apis"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerCloudAccountRouter)
}

// registerCloudAccountRouter 云账号 AK 管理（PRD F12）：AK/SK AES-GCM
// 加密落库，接口响应一律脱敏（仅末 4 位）。handler 均读调用方数据权限，
// 路由组按 checksilent 的 datascope-route-unguarded 要求挂 PermissionAction。
//
// 权限标识 cloud:account:list|query|add|edit|del，对应 sys_menu/sys_api
// 种子统一在 R2-M 写入；种子就位前 Casbin 未授权返回 403 属预期。
func registerCloudAccountRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/cloud-account").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), apis.GetAccountList)
		r.GET("/:id", actions.PermissionAction(), apis.GetAccount)
		r.POST("", actions.PermissionAction(), apis.AddAccount)
		r.PUT("", actions.PermissionAction(), apis.UpdateAccount)
		r.DELETE("", actions.PermissionAction(), apis.DeleteAccount)
	}
}
