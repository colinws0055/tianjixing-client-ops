package api

import "tianjixing/client-ops/app/audit/router"

func init() {
	// 注册操作审计路由（app/audit/router 的 InitRouter 经 runStartupHooks 调度）。
	AppRouters = append(AppRouters, router.InitRouter)
}
