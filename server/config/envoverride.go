// Package config 的环境变量覆盖助手（R4-1，R4-4 既知缺口的落地）。
//
// 这是启动期的一次性补丁：把部署密钥类配置（内部 JWT 密钥、小程序端
// JWT 密钥、微信登录凭据、数据库 DSN）从环境变量打进已装载的配置全局，
// 让 compose/k8s 部署只需注入环境变量，不必改配置文件重新提交。
//
// 约束（违反即静默失效）：
//   - 必须在配置装载完成之后调用。core 的装载解码（json.Unmarshal 到
//     既有的非空指针）会用文件值原样覆盖全局字段，装载前写入会被冲掉。
//   - 又必须在消费方读取之前调用——尤其是 database.source：装载与建连
//     都发生在 bootstrap.SetupConfig 的一次调用内部（装载 → 解码 →
//     multiDatabase → 跑回调，database.Setup 在回调里读 DSN 建连），
//     所以唯一正确的位置是 SetupConfig 回调列表的第一个（装载完成后、
//     其余资源回调之前）。放在整个 SetupConfig 之后 DSN 覆盖就来不及了。
//   - 白名单逐字段覆盖，不做反射扫描：多一个可覆盖项就多写一行，避免
//     意外的环境变量名撞上意外的配置字段。
//   - 空串与未设置等价，跳过且不打日志——compose 的 ${VAR:-} 展开会在
//     未设置时注入空串，把空串当「覆盖为空」会让缺凭据的部署打崩。
//   - 日志只报变量名与配置项名，不打印值——五项里有四项是密钥/DSN，
//     统一不打比按项区分更不容易漏。
//   - 热更新（配置文件 reload）会重新走装载解码，把被覆盖的字段还原
//     为文件值；本助手挂在 Setup/SetupConfig 的回调列表里，reload 时
//     会随回调重新执行，覆盖不丢失。部署形态（compose）不触发热更新。
package config

import (
	"os"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	sdkconfig "github.com/go-admin-team/go-admin-core/v2/sdk/config"
)

// ApplyEnvOverrides 按白名单把环境变量覆盖进配置全局。
//
// 调用时机见文件头注释。每次生效打一条 INFO（不含值）；跳过无日志。
func ApplyEnvOverrides() {
	// 闭包统一「非空才覆盖 + 打日志」的形状；对 DatabaseConfig.Source
	// 额外同步 DatabasesConfig 各租户项，理由见下方单独分支。
	apply := func(value, envName, configPath string, set func(string)) {
		if value == "" {
			return
		}
		set(value)
		log.Infof("环境变量 %s 已覆盖配置项 %s", envName, configPath)
	}

	apply(os.Getenv("JWT_SECRET"), "JWT_SECRET", "jwt.secret",
		func(v string) { sdkconfig.JwtConfig.Secret = v })

	apply(os.Getenv("JWT_CLIENT_SIGNINGKEY"), "JWT_CLIENT_SIGNINGKEY", "extend.jwt-client.signingKey",
		func(v string) { ExtConfig.JwtClient.SigningKey = v })

	apply(os.Getenv("WECHAT_APPID"), "WECHAT_APPID", "extend.wechat.appid",
		func(v string) { ExtConfig.Wechat.Appid = v })

	apply(os.Getenv("WECHAT_SECRET"), "WECHAT_SECRET", "extend.wechat.secret",
		func(v string) { ExtConfig.Wechat.Secret = v })

	// database.source 的覆盖要落到两处：单库配置指针（DatabaseConfig，
	// 装载时正是它被解码、再由 multiDatabase 分发）与装载完成后已展开
	// 的多库映射（DatabasesConfig，database.Setup 实际遍历建连的是它，
	// reload 时映射里的指针也可能仍是装载时的旧实例）。只写其一会出现
	// 日志说覆盖了、建连用的还是文件值的静默分叉。
	apply(os.Getenv("DATABASE_SOURCE"), "DATABASE_SOURCE", "database.source",
		func(v string) {
			sdkconfig.DatabaseConfig.Source = v
			for _, db := range sdkconfig.DatabasesConfig {
				db.Source = v
			}
		})
}
