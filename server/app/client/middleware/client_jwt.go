// Package middleware 客户端（微信小程序）JWT 中间件：独立的 gf-jwt 实例，
// 签名密钥取 extend.jwt-client 配置段，与内部 jwt 配置物理分离。
package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
)

// CustomerClaims 客户 token 的业务 claims（R2-6 登录接入后填充真实值）。
// JSON tag 是 R0 定死的接口契约：ping 端点按 contact_id 回显，
// 客户端 JWT 中间件按这些键签发与读取。
type CustomerClaims struct {
	// ContactID 客户联系人 ID（customer_contact.id）
	ContactID  uint   `json:"contact_id"`
	CustomerID uint   `json:"customer_id"`
	OpenID     string `json:"openid"`
}

// claimsToMap 把业务 claims 写进 gf-jwt 的 MapClaims。
// exp / orig_iat 由 TokenGenerator 补齐。
func (c CustomerClaims) claimsToMap() jwt.MapClaims {
	return jwt.MapClaims{
		"contact_id":  c.ContactID,
		"customer_id": c.CustomerID,
		"openid":      c.OpenID,
	}
}

// claimsFromMap 从 gf-jwt 的 MapClaims 读出业务 claims。
// 数值经 JSON 解码后是 json.Number（core 的解析带 WithJSONNumber），
// 用 MapClaims.Int64 做无假设读取，不直接断言类型。
func claimsFromMap(m jwt.MapClaims) CustomerClaims {
	var c CustomerClaims
	if v, ok := m.Int64("contact_id"); ok {
		c.ContactID = uint(v)
	}
	if v, ok := m.Int64("customer_id"); ok {
		c.CustomerID = uint(v)
	}
	if v, ok := m["openid"].(string); ok {
		c.OpenID = v
	}
	return c
}

// unauthorizedClient 校验失败一律 HTTP 401，不透传内部错误详情。
// core 的默认 Unauthorized 返回 HTTP 200，对小程序客户端没有意义，
// 必须在这里覆盖（接口决策：校验失败一律 401）。
func unauthorizedClient(c *gin.Context, _ int, _ string) {
	c.Header("WWW-Authenticate", `JWT realm="client"`)
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
		"code": http.StatusUnauthorized,
		"msg":  "未登录或登录已过期",
	})
}

// payloadFunc 把 Authenticator / TokenGenerator 传入的业务数据写进 token
// claims。R2 的登录实现让 Authenticator 返回 CustomerClaims，本函数是把
// 业务 claims 带进 token 的唯一通道——TokenGenerator 与 LoginHandler 都
// 只拷贝 PayloadFunc 的产物，没有它签出的 token 只剩 exp / orig_iat。
func payloadFunc(data interface{}) jwt.MapClaims {
	if cc, ok := data.(CustomerClaims); ok {
		return cc.claimsToMap()
	}
	return jwt.MapClaims{}
}

// NewClientMiddleware 构建客户端 JWT 中间件实例。
// signingKey 与 timeout 由调用方从 extend.jwt-client 配置段（或测试值）取：
// 包级不持配置，同一个构造函数同时服务生产挂载与测试签发，签发与校验同源。
func NewClientMiddleware(signingKey []byte, timeout time.Duration) (*jwt.GinJWTMiddleware, error) {
	return jwt.New(&jwt.GinJWTMiddleware{
		Realm:           "client",
		Key:             signingKey,
		Timeout:         timeout,
		MaxRefresh:      time.Hour,
		PayloadFunc:     payloadFunc,
		TokenLookup:     "header: Authorization",
		TokenHeadName:   "Bearer",
		TimeFunc:        time.Now,
		IdentityHandler: identityHandler,
		Unauthorized:    unauthorizedClient,
	})
}

// identityHandler 把 claims 放回 gin context（键 identity），
// 业务侧用 GetCustomerClaims 直接读 JWT_PAYLOAD，不经此绕行。
func identityHandler(c *gin.Context) interface{} {
	return jwt.ExtractClaims(c)
}

// GetCustomerClaims 从请求上下文读出客户业务 claims。
// 仅在客户端 JWT 中间件之后可用；中间件已验签，这里只做解码。
func GetCustomerClaims(c *gin.Context) (CustomerClaims, bool) {
	claims := jwt.ExtractClaims(c)
	if len(claims) == 0 {
		return CustomerClaims{}, false
	}
	return claimsFromMap(claims), true
}
