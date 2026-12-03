package api

import "tianjixing/client-ops/app/contract/router"

func init() {
	// 注册合同路由（app/contract/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
