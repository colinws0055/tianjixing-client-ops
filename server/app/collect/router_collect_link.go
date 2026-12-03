package collect

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/collect/apis"
	"tianjixing/client-ops/app/collect/models"
	dto "tianjixing/client-ops/app/collect/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

// routerCheckRole 需认证的内部管理路由注册表（业务模块惯例：init() 自注册，
// InitRouter 统一挂到 /api/v1 组）。
var routerCheckRole = make([]func(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware), 0)

func init() {
	routerCheckRole = append(routerCheckRole, registerCollectLinkRouter)
}

// registerCollectLinkRouter 收集链接内部管理（F10 外发通道的内部侧）。
//
// GET 列表（projectId 过滤，走通用 Index）；POST 创建（凭码服务端生成，
// days 缺省 14、范围 1–90）；PUT /revoke 撤销。
// 权限标识 collect:link:list|add|revoke，对应 sys_menu/sys_api 种子统一
// 在 R2-M 写入；种子就位前 Casbin 未授权返回 403 属预期。
func registerCollectLinkRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/collect-link").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.CollectLink, dto.CollectLinkSearch]())
		r.POST("", actions.PermissionAction(), apis.AddCollectLink)
		r.PUT("/revoke", actions.PermissionAction(), apis.RevokeCollectLink)
	}
}
