package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/cloud/apis"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerCloudResourceRouter)
}

// registerCloudResourceRouter 云资源内部接口（PRD F14 费用双价）：列表含
// 成本/售价/差价，售价由后台手工设置（同步任务不覆盖）。请求体不含凭据
//（只有 resourceId/salePrice），不在 logger 脱敏挡板的前缀内，操作日志
// 照常记录。
//
// 权限标识 cloud:resource:list|price，对应 sys_menu/sys_api 种子统一在
// R2-M 写入；种子就位前 Casbin 未授权返回 403 属预期。
func registerCloudResourceRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/cloud-resource").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), apis.GetResourceList)
		r.PUT("/price", actions.PermissionAction(), apis.SetResourcePrice)
	}
}
