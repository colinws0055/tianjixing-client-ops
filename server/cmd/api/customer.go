package api

import "tianjixing/client-ops/app/customer/router"

func init() {
	// 注册客户路由（app/customer/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
