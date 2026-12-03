package config

import (
	"testing"

	sdkconfig "github.com/go-admin-team/go-admin-core/v2/sdk/config"
)

// saveGlobalState 拍下被 ApplyEnvOverrides 写动的全局现场。
//
// 该助手是启动期补丁，写的都是包级全局（本包 ExtConfig 与 core 的
// sdkconfig 两个单例）；测试必须把现场还原，否则一个用例写的值会
// 泄漏给同包后续用例（go test 不回滚包级变量）。
func saveGlobalState(t *testing.T) (restore func()) {
	t.Helper()
	extBackup := ExtConfig
	jwtBackup := *sdkconfig.JwtConfig
	dbBackup := *sdkconfig.DatabaseConfig
	return func() {
		ExtConfig = extBackup
		*sdkconfig.JwtConfig = jwtBackup
		*sdkconfig.DatabaseConfig = dbBackup
	}
}

// seedFileValues 模拟「配置文件装载完成后」的现场：五个目标字段都带着
// 文件值，覆盖逻辑要么改写它们、要么保持不动。
func seedFileValues() {
	ExtConfig.JwtClient.SigningKey = "file-jwt-client-key"
	ExtConfig.Wechat.Appid = "file-appid"
	ExtConfig.Wechat.Secret = "file-wx-secret"
	sdkconfig.JwtConfig.Secret = "file-jwt-secret"
	sdkconfig.DatabaseConfig.Source = "file-dsn"
}

func TestApplyEnvOverridesOverwritesWhenEnvIsNonEmpty(t *testing.T) {
	restore := saveGlobalState(t)
	defer restore()
	seedFileValues()

	t.Setenv("JWT_SECRET", "env-jwt-secret")
	t.Setenv("JWT_CLIENT_SIGNINGKEY", "env-jwt-client-key")
	t.Setenv("WECHAT_APPID", "env-appid")
	t.Setenv("WECHAT_SECRET", "env-wx-secret")
	t.Setenv("DATABASE_SOURCE", "env-dsn")

	ApplyEnvOverrides()

	if got := sdkconfig.JwtConfig.Secret; got != "env-jwt-secret" {
		t.Errorf("JWT_SECRET 未覆盖 jwt.secret：got %q", got)
	}
	if got := ExtConfig.JwtClient.SigningKey; got != "env-jwt-client-key" {
		t.Errorf("JWT_CLIENT_SIGNINGKEY 未覆盖 extend.jwt-client.signingKey：got %q", got)
	}
	if got := ExtConfig.Wechat.Appid; got != "env-appid" {
		t.Errorf("WECHAT_APPID 未覆盖 extend.wechat.appid：got %q", got)
	}
	if got := ExtConfig.Wechat.Secret; got != "env-wx-secret" {
		t.Errorf("WECHAT_SECRET 未覆盖 extend.wechat.secret：got %q", got)
	}
	if got := sdkconfig.DatabaseConfig.Source; got != "env-dsn" {
		t.Errorf("DATABASE_SOURCE 未覆盖 database.source：got %q", got)
	}
}

func TestApplyEnvOverridesKeepsFileValuesWhenEnvEmptyOrUnset(t *testing.T) {
	restore := saveGlobalState(t)
	defer restore()
	seedFileValues()

	// 空串与未设置都视为「未提供」，文件值原样保留。
	t.Setenv("JWT_SECRET", "")
	t.Setenv("WECHAT_APPID", "")
	// JWT_CLIENT_SIGNINGKEY / WECHAT_SECRET / DATABASE_SOURCE 未设置。

	ApplyEnvOverrides()

	if got := sdkconfig.JwtConfig.Secret; got != "file-jwt-secret" {
		t.Errorf("JWT_SECRET 空串不应改动 jwt.secret：got %q", got)
	}
	if got := ExtConfig.JwtClient.SigningKey; got != "file-jwt-client-key" {
		t.Errorf("未设置的 JWT_CLIENT_SIGNINGKEY 不应改动 signingKey：got %q", got)
	}
	if got := ExtConfig.Wechat.Appid; got != "file-appid" {
		t.Errorf("WECHAT_APPID 空串不应改动 wechat.appid：got %q", got)
	}
	if got := ExtConfig.Wechat.Secret; got != "file-wx-secret" {
		t.Errorf("未设置的 WECHAT_SECRET 不应改动 wechat.secret：got %q", got)
	}
	if got := sdkconfig.DatabaseConfig.Source; got != "file-dsn" {
		t.Errorf("未设置的 DATABASE_SOURCE 不应改动 database.source：got %q", got)
	}
}

// WECHAT_APPID 只许改 appid：两个变量改同一段配置的两个字段，改一个
// 不能把另一个也带走。
func TestApplyEnvOverridesWechatAppidLeavesSecretAlone(t *testing.T) {
	restore := saveGlobalState(t)
	defer restore()
	seedFileValues()

	t.Setenv("WECHAT_APPID", "env-appid")

	ApplyEnvOverrides()

	if got := ExtConfig.Wechat.Appid; got != "env-appid" {
		t.Errorf("WECHAT_APPID 未覆盖 wechat.appid：got %q", got)
	}
	if got := ExtConfig.Wechat.Secret; got != "file-wx-secret" {
		t.Errorf("WECHAT_APPID 不应改动 wechat.secret：got %q", got)
	}
}
