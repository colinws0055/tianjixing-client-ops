package api

import "tianjixing/client-ops/app/jobs/router"

func init() {
	// 注册定时任务路由（app/jobs/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
