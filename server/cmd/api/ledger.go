package api

import "tianjixing/client-ops/app/ledger/router"

func init() {
	// 注册台账导入路由（app/ledger/router 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, router.InitRouter)
}
