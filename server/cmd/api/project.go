package api

import "tianjixing/client-ops/app/project/router"

func init() {
	// 注册项目管理路由（app/project/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
