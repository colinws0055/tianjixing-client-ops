// Package client 客户端（微信小程序）模块：/api/client 路由组，
// 独立的客户 JWT 体系（签名密钥与内部 jwt 配置物理分离），
// 不套内部 RBAC / Casbin 中间件。
package client

import (
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"

	"tianjixing/client-ops/app/client/apis"
	clientmw "tianjixing/client-ops/app/client/middleware"
	ext "tianjixing/client-ops/config"
)

// APIPrefix 客户端路由组前缀，R0 定死的接口契约，R2 沿用。
const APIPrefix = "/api/client"

// defaultClientTimeout 客户端 token 默认有效期（秒），配置缺省时使用。
const defaultClientTimeout = 86400

// MountRoutes 把 /api/client 路由组挂到 r 上。
// signingKey 与 timeout 由调用方给定：生产路径从 extend.jwt-client 读，
// 测试用测试值直呼本函数，签发与校验同源。
func MountRoutes(r *gin.Engine, signingKey []byte, timeout time.Duration) {
	mw, err := clientmw.NewClientMiddleware(signingKey, timeout)
	if err != nil {
		// 与内部 JWT 同一口径：没有 JWT 中间件的进程不得开始服务请求。
		log.Fatalf("client JWT init error: %s", err.Error())
	}

	g := r.Group(APIPrefix)
	{
		// 登录桩无需认证；R2-6 原地替换实现，路由与签名不变。
		g.POST("/login", apis.Login)
		// 受保护端点挂客户端 JWT 中间件。
		g.GET("/ping", mw.MiddlewareFunc(), apis.Ping)
		// F11：名下项目与清单（列表/详情/上传/确认），全部走客户端
		// JWT，不套内部 RBAC/Casbin/数据权限（归属校验口径见各 handler）。
		g.GET("/projects", mw.MiddlewareFunc(), apis.ListProjects)
		g.GET("/projects/:id", mw.MiddlewareFunc(), apis.GetProject)
		g.POST("/checklist-item/:id/file", mw.MiddlewareFunc(), apis.UploadItemFile)
		g.PUT("/checklist-item/:id/confirm", mw.MiddlewareFunc(), apis.ConfirmItem)
		// F11 费用：名下云资源费用列表（仅售价，PRD §5 成本保密红线，
		// DTO 见 apis/cloud.go），同组客户端 JWT。
		g.GET("/cloud-resources", mw.MiddlewareFunc(), apis.ListCloudResources)
		// F19：客户工单提交、名下列表、详情时间线与追加评论。
		g.POST("/tickets", mw.MiddlewareFunc(), apis.CreateTicket)
		g.GET("/tickets", mw.MiddlewareFunc(), apis.ListTickets)
		g.GET("/tickets/:id", mw.MiddlewareFunc(), apis.GetTicket)
		g.POST("/tickets/:id/comments", mw.MiddlewareFunc(), apis.AddTicketComment)
	}
}

// InitRouter 生产挂载入口：经 cmd/api 的 AppRouters 在启动时执行。
// 签名密钥与有效期取自 extend.jwt-client 配置段（settings.yml 的
// jwt-client 段，与内部 jwt 段物理分离）。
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

	key := ext.ExtConfig.JwtClient.SigningKey
	if key == "" {
		log.Fatal("extend.jwt-client.signingKey is not configured; the client API refuses to serve with the internal signing key")
	}
	timeout := time.Duration(defaultClientTimeout) * time.Second
	if t := ext.ExtConfig.JwtClient.Timeout; t != 0 {
		timeout = time.Duration(t) * time.Second
	}

	MountRoutes(r, []byte(key), timeout)
}
