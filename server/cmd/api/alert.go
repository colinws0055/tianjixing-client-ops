package api

import "tianjixing/client-ops/app/alert/router"

func init() {
	// 注册提醒规则路由（app/alert/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
