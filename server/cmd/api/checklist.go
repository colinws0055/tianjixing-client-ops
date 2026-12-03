package api

import "tianjixing/client-ops/app/checklist/router"

func init() {
	// 注册交付清单路由（app/checklist/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
