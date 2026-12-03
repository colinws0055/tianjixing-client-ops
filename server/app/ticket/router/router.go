package router

import (
	"os"

	"github.com/gin-gonic/gin"
	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	common "tianjixing/client-ops/common/middleware"
)

// InitRouter 工单模块路由初始化，经 cmd/api 的 AppRouters 调度。
func InitRouter() {
	h := sdk.Runtime.GetEngine()
	if h == nil {
		log.Fatal("not found engine...")
		os.Exit(-1)
	}
	r, ok := h.(*gin.Engine)
	if !ok {
		log.Fatal("not support other engine")
		os.Exit(-1)
	}
	initRouter(r, common.GetAuthMiddleware())
}
