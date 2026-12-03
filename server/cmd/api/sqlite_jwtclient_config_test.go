package api

import (
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/config/source/file"
	"github.com/go-admin-team/go-admin-core/v2/sdk/bootstrap"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	ext "tianjixing/client-ops/config"
)

// TestSqliteConfigHasJwtClient：settings.sqlite.yml 必须带 extend.jwt-client 段。
// 缺此段时带 client 路由启动会 Fatal（app/client 拒绝用内部 jwt 密钥兜底）——
// 本测试是「本地运行」文档承诺的回归守护。
func TestSqliteConfigHasJwtClient(t *testing.T) {
	config.ExtendConfig = &ext.ExtConfig
	bootstrap.SetupConfig(
		file.NewSource(file.WithPath("../../config/settings.sqlite.yml")),
		func() {},
	)
	if ext.ExtConfig.JwtClient.SigningKey == "" {
		t.Fatal("settings.sqlite.yml lacks extend.jwt-client.signingKey; client routes would Fatal at startup")
	}
	t.Logf("jwt-client.signingKey=%q timeout=%d", ext.ExtConfig.JwtClient.SigningKey, ext.ExtConfig.JwtClient.Timeout)
}
