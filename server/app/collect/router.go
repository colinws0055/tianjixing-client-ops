// Package collect 外发凭码收集模块（PRD F10 外发通道）：
//
//   - /api/collect 公开路由组：凭码即凭证，免 JWT、不套内部 RBAC/Casbin/
//     数据权限中间件；verify 与 upload 分别按客户端 IP 固定窗口限速
//     （10 次/分 与 30 次/分，两个独立窗口，gin.H 直写风格，与
//     /api/client 组同口径）；
//   - /collect/:code 收集页：embed 的单文件静态页（无构建、无外部资源），
//     页面 JS 从路径取凭码调 verify；
//   - /api/v1/collect-link 内部管理路由：正常 JWT + Casbin + 数据权限链
//     （router_collect_link.go 的 init() 自注册）。
package collect

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"

	"tianjixing/client-ops/app/collect/apis"
	"tianjixing/client-ops/app/collect/service"
	common "tianjixing/client-ops/common/middleware"
)

// APIPrefix 公开路由组前缀。
const APIPrefix = "/api/collect"

// rateLimitMsg 限速拒绝文案（PRD §6.2 口径，简报逐字规定）。
const rateLimitMsg = "尝试过于频繁，请稍后再试"

// collectPage embed 的收集页（单文件 HTML+内联 CSS/JS，无外部资源）。
//
//go:embed web/index.html
var collectPage []byte

// MountRoutes 把公开路由组与收集页挂到 r 上。verifyLimiter / uploadLimiter
// 由调用方给定（生产各用真实时钟，测试注入假时钟，共享同一个时钟注入即可）；
// 任一为 nil 表示该窗口不限速（仅测试用）。
//
// 最终审查修复 2：verify 与 upload 拆成两个独立限速窗口——verify 维持
// 10 次/分/IP（PRD §6.2 的防爆破语义不变），upload 单独 30 次/分/IP
// （防滥用兜底），合法上传不再挤占验码配额、两窗口互不挤占。
func MountRoutes(r *gin.Engine, verifyLimiter, uploadLimiter *service.FixedWindowLimiter) {
	g := r.Group(APIPrefix)
	if verifyLimiter != nil {
		g.POST("/verify", RateLimit(verifyLimiter), apis.Verify)
	} else {
		g.POST("/verify", apis.Verify)
	}
	if uploadLimiter != nil {
		g.POST("/upload", RateLimit(uploadLimiter), apis.Upload)
	} else {
		g.POST("/upload", apis.Upload)
	}
	// 收集页：不注册任何内部中间件；凭码由页面 JS 从 URL 路径取出。
	r.GET("/collect/:code", ServePage)
}

// ServePage 返回收集页。页面无外部资源，凭码从路径取、失败可手输。
func ServePage(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", collectPage)
}

// RateLimit 每 IP 每分钟固定窗口限速中间件：超限 429。
//
// key 取 c.ClientIP()：本服务单机部署、经前置网关反代，gin 默认信任
// 代理链、取 X-Forwarded-For 最左值——PRD 只要求每 IP 限速，不要求
// 防伪造，可接受（伪造头只会绕过自己的限速窗口，不影响他人）。
// verify 与 upload 各挂各的 limiter 实例（两个独立窗口，见 MountRoutes）。
func RateLimit(l *service.FixedWindowLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.Allow(c.ClientIP()) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"code": http.StatusTooManyRequests,
				"msg":  rateLimitMsg,
			})
			return
		}
		c.Next()
	}
}

// InitRouter 生产挂载入口：经 cmd/api 的 AppRouters 在启动时执行。
// 公开组与收集页之外，还挂内部管理路由（/api/v1/collect-link，正常
// 认证链；routerCheckRole 由 router_collect_link.go 的 init() 自注册）。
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

	MountRoutes(r,
		service.NewFixedWindowLimiter(service.PerIPMinuteLimit, nil),
		service.NewFixedWindowLimiter(service.UploadPerIPMinuteLimit, nil))

	authMiddleware := common.GetAuthMiddleware()
	v1 := r.Group("/api/v1")
	for _, f := range routerCheckRole {
		f(v1, authMiddleware)
	}
}
