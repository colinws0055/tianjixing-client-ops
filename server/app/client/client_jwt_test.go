package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	clientmw "tianjixing/client-ops/app/client/middleware"
	customermodels "tianjixing/client-ops/app/customer/models"
)

// CustomerClaims 是客户端 token 业务 claims 的类型别名：简报中的测试代码
// 逐字使用 CustomerClaims 字面量，别名让它在本包内直接可用。
type CustomerClaims = clientmw.CustomerClaims

// testClientSigningKey 客户端 JWT 的测试签名密钥，取值与内部 jwt 密钥不同。
const testClientSigningKey = "client-test-signing-key"

// newClientTestRouter 只挂载 /api/client 路由组，签名密钥用测试值，
// 不读取全局配置，与生产挂载路径（MountRoutes）同源。
func newClientTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	MountRoutes(r, []byte(testClientSigningKey), time.Hour)
	return r
}

// issueTestClientJWT 用与 newClientTestRouter 相同的签名密钥签发客户 token：
// 同一构造函数、同一密钥，签发与校验同源。
func issueTestClientJWT(t *testing.T, claims CustomerClaims) string {
	t.Helper()
	mw, err := clientmw.NewClientMiddleware([]byte(testClientSigningKey), time.Hour)
	if err != nil {
		t.Fatalf("构建客户端 JWT 中间件失败: %v", err)
	}
	tok, _, err := mw.TokenGenerator(claims)
	if err != nil {
		t.Fatalf("签发客户 token 失败: %v", err)
	}
	return tok
}

// issueTestAdminJWT 用内部 jwt 配置的 SigningKey（config.JwtConfig.Secret）
// 签发一个 gf-jwt token。测试要证明的是：换了签名密钥的 token 被客户路由组拒绝，
// 不需要为此启动完整的内部服务。
func issueTestAdminJWT(t *testing.T) string {
	t.Helper()
	previous := config.JwtConfig.Secret
	config.JwtConfig.Secret = "internal-secret-not-the-client-one"
	t.Cleanup(func() { config.JwtConfig.Secret = previous })

	mw, err := jwt.New(&jwt.GinJWTMiddleware{
		Realm:    "test zone",
		Key:      []byte(config.JwtConfig.Secret),
		Timeout:  time.Hour,
		TimeFunc: time.Now,
	})
	if err != nil {
		t.Fatalf("构建内部 JWT 中间件失败: %v", err)
	}
	tok, _, err := mw.TokenGenerator(map[string]interface{}{})
	if err != nil {
		t.Fatalf("签发内部 token 失败: %v", err)
	}
	return tok
}

// 以下两个测试函数为简报原文，逐字使用。

func TestClientRoutesAuthIsolation(t *testing.T) {
	r := newClientTestRouter(t) // 仅挂载 /api/client 组，SigningKey 用测试值

	// 客户 JWT 访问受保护端点 → 200 且回显 ContactID
	tok := issueTestClientJWT(t, CustomerClaims{ContactID: 7, CustomerID: 9, OpenID: "oX"})
	req := httptest.NewRequest("GET", "/api/client/ping", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != 200 {
		t.Fatalf("client token: want 200, got %d", res.Code)
	}
	if !strings.Contains(res.Body.String(), `"contact_id":7`) {
		t.Fatalf("client token: ContactID not echoed: %s", res.Body.String())
	}

	// 内部 JWT（用内部 jwt 配置的 SigningKey 签发）→ 401
	adminTok := issueTestAdminJWT(t)
	req2 := httptest.NewRequest("GET", "/api/client/ping", nil)
	req2.Header.Set("Authorization", "Bearer "+adminTok)
	res2 := httptest.NewRecorder()
	r.ServeHTTP(res2, req2)
	if res2.Code != http.StatusUnauthorized {
		t.Fatalf("admin token must be rejected: want 401, got %d", res2.Code)
	}

	// 无 token → 401
	req3 := httptest.NewRequest("GET", "/api/client/ping", nil)
	res3 := httptest.NewRecorder()
	r.ServeHTTP(res3, req3)
	if res3.Code != http.StatusUnauthorized {
		t.Fatalf("no token: want 401, got %d", res3.Code)
	}
}

// TestClientLoginWithoutWechatConfigFailsClosed 原地取代 R0 桩测试
// TestClientLoginStub（当时断言 501）。真实契约下，未配置微信凭据
//（进程未加载 extend.wechat.appid/secret，本测试即此形态）时登录按
//「微信登录失败」分支失败关闭：HTTP 200 + code 500 + 固定文案，
// 不发起任何对外请求、进程不崩。六分支的完整契约见 apis/login_test.go。
func TestClientLoginWithoutWechatConfigFailsClosed(t *testing.T) {
	// 生产由引擎级 WithContextDb 中间件把 db 注入请求上下文，这里同口径
	// 注入内存库，再按生产形态挂载路由组。
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&customermodels.CustomerContact{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("db", db) })
	MountRoutes(r, []byte(testClientSigningKey), time.Hour)

	req := httptest.NewRequest("POST", "/api/client/login", strings.NewReader(`{"code":"stub"}`))
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("login: want HTTP 200, got %d（body: %s）", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), `"code":500`) {
		t.Fatalf("login: want code 500（微信登录失败分支），got %s", res.Body.String())
	}
	if !strings.Contains(res.Body.String(), "微信登录失败，请稍后重试") {
		t.Fatalf("login: 固定文案缺失: %s", res.Body.String())
	}
}
