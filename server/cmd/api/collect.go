package api

import "tianjixing/client-ops/app/collect"

func init() {
	// 注册外发凭码收集路由（app/collect 的 InitRouter 经 runStartupHooks 调度：
	// /api/collect 公开组 + /collect/:code 收集页 + /api/v1/collect-link 内部管理）
	AppRouters = append(AppRouters, collect.InitRouter)
}
