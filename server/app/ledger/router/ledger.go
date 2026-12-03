package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/ledger/apis"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerLedgerImportRouter)
}

// registerLedgerImportRouter 台账一次性导入（PRD F21）：客户/合同/云资源
// 三模板的导入与模板下载。权限标识三组：ledger:import:customer|contract|resource，
// 模板下载 GET 与对应 POST 同标识（不单独设权限点），种子统一在 R3-M 写入；
// 种子就位前 Casbin 未授权返回 403 属预期。
//
// 导入只写入行数据（create_by 已注入操作人），不读调用方数据范围，故不挂
// actions.PermissionAction()——数据权限过滤是查询语义，对批量写入无从谈起。
func registerLedgerImportRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/ledger-import").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.POST("/customer", apis.ImportCustomers)
		r.POST("/contract", apis.ImportContracts)
		r.POST("/resource", apis.ImportResources)
		r.GET("/customer/template", apis.CustomerTemplate)
		r.GET("/contract/template", apis.ContractTemplate)
		r.GET("/resource/template", apis.ResourceTemplate)
	}
}
