package api

import "tianjixing/client-ops/app/client"

func init() {
	// 注册小程序端路由（app/client 的 InitRouter 经 runStartupHooks 调度）
	AppRouters = append(AppRouters, client.InitRouter)
}
