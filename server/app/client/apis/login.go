package apis

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	clientmw "tianjixing/client-ops/app/client/middleware"
	"tianjixing/client-ops/app/client/service"
	"tianjixing/client-ops/config"
)

// 登录响应的业务码与文案，接口契约定死（R2-6 简报）：
// 六分支的 code/msg 不经推导直接写死在这里，改文案即改契约。
const (
	loginMsgOK           = "登录成功"
	loginMsgNeedPhone    = "请授权手机号完成绑定"
	loginMsgUnregistered = "手机号未登记，请联系管理员"
	loginMsgTaken        = "该手机号已绑定其他微信，请联系管理员"
	loginMsgWechatFailed = "微信登录失败，请稍后重试"
	loginMsgInternal     = "登录失败，请稍后重试"

	loginCodeNeedPhone    = 2001
	loginCodeUnregistered = 2002
	loginCodeTaken        = 2003
)

// loginDefaultTimeout 配置缺省时的 token 有效期，与 app/client InitRouter
// 的缺省口径一致（defaultClientTimeout = 86400 秒；两个包不能互引常量，
// 口径在此对齐）。
const loginDefaultTimeout = 24 * time.Hour

// 登录编排的包级依赖：生产从配置惰性构建一次并缓存（见 loginDeps），
// 测试直接改写注入假实现（见 login_test.go）。
var (
	loginMu     sync.Mutex
	loginWechat service.WechatClient
	loginIssuer *jwt.GinJWTMiddleware
)

// Login 微信登录（R2-6，原地替换 R0 的 501 桩，路由与签名不变）。
//
//	code2session 换 openid → 联系人匹配与绑定编排 → 客户 JWT 签发。
//	POST /api/client/login  body {code string, phoneCode string 可选}
//
// 微信侧失败一律 HTTP 200 + {code:500} + 固定文案，不透传微信错误详情
//（详情只进服务端日志）；内部故障 HTTP 500，不冒充微信错误。
// 响应风格与 ping.go 一致：gin.H 直写，不套内部 RBAC/Casbin。
func Login(c *gin.Context) {
	var req struct {
		Code      string `json:"code" binding:"required"`
		PhoneCode string `json:"phoneCode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "code 必填"})
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "数据库连接获取失败"})
		return
	}
	wx, issuer, err := loginDeps()
	if err != nil {
		log.Errorf("client login: 初始化登录依赖失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": loginMsgInternal})
		return
	}

	res := service.LoginOrBind(c.Request.Context(), db, wx, strings.TrimSpace(req.Code), strings.TrimSpace(req.PhoneCode))
	switch res.Outcome {
	case service.LoginOK:
		var openid string
		if res.Contact.WxOpenid != nil {
			openid = *res.Contact.WxOpenid
		}
		token, _, err := issuer.TokenGenerator(clientmw.CustomerClaims{
			ContactID:  uint(res.Contact.ContactId),
			CustomerID: uint(res.Contact.CustomerId),
			OpenID:     openid,
		})
		if err != nil {
			log.Errorf("client login: 签发客户 token 失败: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": loginMsgInternal})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"code":       http.StatusOK,
			"msg":        loginMsgOK,
			"token":      token,
			"contactId":  res.Contact.ContactId,
			"customerId": res.Contact.CustomerId,
		})
	case service.LoginNeedPhone:
		c.JSON(http.StatusOK, gin.H{"code": loginCodeNeedPhone, "msg": loginMsgNeedPhone})
	case service.LoginPhoneUnregistered:
		c.JSON(http.StatusOK, gin.H{"code": loginCodeUnregistered, "msg": loginMsgUnregistered})
	case service.LoginPhoneTaken:
		c.JSON(http.StatusOK, gin.H{"code": loginCodeTaken, "msg": loginMsgTaken})
	case service.LoginWechatFailed:
		// 微信侧失败不透传详情：错误细节（errcode/errmsg/网络错误）只进日志。
		log.Errorf("client login: 微信侧调用失败: %v", res.Cause)
		c.JSON(http.StatusOK, gin.H{"code": http.StatusInternalServerError, "msg": loginMsgWechatFailed})
	default: // service.LoginInternal
		log.Errorf("client login: 内部故障: %v", res.Cause)
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": loginMsgInternal})
	}
}

// loginDeps 返回登录编排的两个包级依赖：微信客户端、客户端 token 签发器。
//
// 生产：首次登录时从配置构建一次并缓存。签发器与校验中间件读同一配置段
// extend.jwt-client、走同一构造函数 NewClientMiddleware，签发与校验同源
//（进程无该配置时 InitRouter 已在启动时拒绝服务，走不到这里）。
// 测试：login_test.go 直接改写包级变量注入假实现，本函数见值即返回，
// 不会覆盖注入。微信凭据缺失时客户端照常构建，但两个换号方法会在发起
// 任何请求前直接拒绝（ErrWechatNotConfigured），登录按「微信登录失败」
// 分支失败关闭。
func loginDeps() (service.WechatClient, *jwt.GinJWTMiddleware, error) {
	loginMu.Lock()
	defer loginMu.Unlock()

	if loginWechat == nil {
		loginWechat = service.NewWechatClient(
			config.ExtConfig.Wechat.Appid,
			config.ExtConfig.Wechat.Secret,
			config.ExtConfig.Wechat.BaseURL,
		)
	}
	if loginIssuer == nil {
		timeout := time.Duration(config.ExtConfig.JwtClient.Timeout) * time.Second
		if config.ExtConfig.JwtClient.Timeout == 0 {
			timeout = loginDefaultTimeout
		}
		mw, err := clientmw.NewClientMiddleware([]byte(config.ExtConfig.JwtClient.SigningKey), timeout)
		if err != nil {
			return nil, nil, err
		}
		loginIssuer = mw
	}
	return loginWechat, loginIssuer, nil
}
