package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/contract/apis"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerContractRouter)
}

// registerContractRouter 合同登记。
//
// 全部走自定义 handler：合同的数据范围跟随所挂靠的客户，通用动作按合同自身的 create_by 过滤，
// 且不校验 customerId 是否可见，无法满足客户范围语义。
func registerContractRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/contract").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), apis.ListContracts)
		r.GET("/:id", actions.PermissionAction(), apis.GetContract)
		r.POST("", actions.PermissionAction(), apis.CreateContract)
		r.PUT("", actions.PermissionAction(), apis.UpdateContract)
		r.DELETE("", actions.PermissionAction(), apis.DeleteContract)
	}
}
