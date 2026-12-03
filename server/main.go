package main

import (
	"tianjixing/client-ops/cmd"
)

//go:generate swag init --parseDependency --parseDepth=6 --instanceName admin -o ./docs/admin

// @title 客户全生命周期管理系统 API
// @version 1.0.0
// @description 客户全生命周期管理系统的后端接口文档（底座：go-admin v2.8.0，MIT）
// @license.name MIT

// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization
func main() {
	cmd.Execute()
}
