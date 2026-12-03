package api

import "tianjixing/client-ops/app/lead/router"

func init() {
	// 注册线索路由（app/lead/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
