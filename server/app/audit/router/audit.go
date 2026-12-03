package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"

	"tianjixing/client-ops/app/audit/apis"
	"tianjixing/client-ops/common/middleware"
)

var routerCheckRole = make([]func(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware), 0)

func init() {
	routerCheckRole = append(routerCheckRole, registerAuditLogRouter)
}

// registerAuditLogRouter 操作审计只读列表。权限标识 audit:log:list，
// sys_menu/sys_api 种子由后续 R3-M 统一写入。
func registerAuditLogRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/audit-log").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", apis.Index)
	}
}

func initRouter(r *gin.Engine, authMiddleware *jwt.GinJWTMiddleware) {
	v1 := r.Group("/api/v1")
	for _, f := range routerCheckRole {
		f(v1, authMiddleware)
	}
}

// InitRouter 审计模块路由初始化，经 cmd/api 的 AppRouters 调度。
func InitRouter() {
	h := sdk.Runtime.GetEngine()
	if h == nil {
		log.Fatal("not found engine...")
		return
	}
	r, ok := h.(*gin.Engine)
	if !ok {
		log.Fatal("not support other engine")
		return
	}
	initRouter(r, middleware.GetAuthMiddleware())
}
