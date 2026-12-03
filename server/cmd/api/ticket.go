package api

import "tianjixing/client-ops/app/ticket/router"

func init() {
	// 注册简单工单内部路由。
	AppRouters = append(AppRouters, router.InitRouter)
}
