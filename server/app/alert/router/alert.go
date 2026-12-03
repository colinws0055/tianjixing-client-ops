package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/alert/apis"
	"tianjixing/client-ops/app/alert/models"
	"tianjixing/client-ops/app/alert/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerAlertRuleRouter, registerAlertRecordRouter)
}

// registerAlertRuleRouter 提醒规则配置（PRD F16）。权限标识
// alert:rule:list|add|edit；不登记 DELETE——四类规则是固定集合，软删行
// 占据 type 唯一索引会让同类型规则无法重建（I4 裁定撤删除能力，启停
// 开关已覆盖「停用某类提醒」的诉求）。鉴权沿用既有 Casbin 菜单/API 授权链路。
func registerAlertRuleRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/alert-rule").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.AlertRule, dto.RuleSearch]())
		r.GET("/:id", actions.PermissionAction(), actions.View[models.AlertRule, dto.RuleById]())
		r.POST("", actions.PermissionAction(), actions.Create[models.AlertRule, dto.RuleControl]())
		// PUT 弃用通用 Update（I3）：显式 Select 保证清空 webhook 落库，
		// 且 type 不可改。
		r.PUT("", actions.PermissionAction(), apis.UpdateAlertRule)
	}
}

// registerAlertRecordRouter 提醒记录查询与认领（PRD F18 静默与认领）。
//
// GET 只读列表（status/type 过滤 + 分页，通用 Action Index）；
// PUT /claim 认领：事务内先读后写带状态守卫，仅 pending/sent 可认领，
// 认领置 claimed 后扫描器对同对象同类型保持静默（R3-2 静默查询内建）。
// 权限标识 alert:record:list|claim，对应 sys_menu/sys_api 种子统一在
// R3-M 写入；种子就位前 Casbin 未授权返回 403 属预期。
func registerAlertRecordRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/alert-record").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.AlertRecord, dto.RecordSearch]())
		r.PUT("/claim", actions.PermissionAction(), apis.ClaimAlertRecord)
	}
}
