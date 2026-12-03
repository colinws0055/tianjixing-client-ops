package api

import "tianjixing/client-ops/app/cloud/router"

func init() {
	// 注册云账号管理路由（app/cloud/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
