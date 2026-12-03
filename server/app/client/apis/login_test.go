package apis

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	clientmw "tianjixing/client-ops/app/client/middleware"
	"tianjixing/client-ops/app/client/service"
	customermodels "tianjixing/client-ops/app/customer/models"
)

// loginTestSigningKey 登录测试的客户端 token 签名密钥。与校验中间件共用
// 同一取值、同一构造函数，签发与校验同源（client 包测试另持
// testClientSigningKey，两个测试包互不可见）。
const loginTestSigningKey = "login-test-signing-key"

// openLoginDB 建出只含 customer_contact 的内存库（登录编排只读写这张表）。
func openLoginDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&customermodels.CustomerContact{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// seedContact 落一行联系人；openid 为空串时落 NULL（未绑定）。
func seedContact(t *testing.T, db *gorm.DB, customerId int, name, phone, openid string) customermodels.CustomerContact {
	t.Helper()
	c := customermodels.CustomerContact{CustomerId: customerId, ContactName: name, Phone: phone}
	if openid != "" {
		c.WxOpenid = &openid
	}
	if err := db.Create(&c).Error; err != nil {
		t.Fatalf("insert contact: %v", err)
	}
	return c
}

// fakeWechatServer 假微信（httptest）：登录链路用到的三个端点按微信约定
// 实现，code→openid、phoneCode→手机号的映射由测试注入。
// tokenFetch 统计 stable_token 被调用次数（access_token 缓存断言用）。
type fakeWechatServer struct {
	srv     *httptest.Server
	openids map[string]string // js_code → openid
	phones  map[string]string // phone_code → 手机号

	tokenMu    sync.Mutex
	tokenFetch int
}

// upstreamSecret 上游错误详情的标记串：任何响应正文都不允许出现它
//（接口决策：不透传微信错误详情）。
const upstreamSecret = "UPSTREAM-SECRET-DETAIL"

func newFakeWechatServer(t *testing.T) *fakeWechatServer {
	t.Helper()
	f := &fakeWechatServer{openids: map[string]string{}, phones: map[string]string{}}
	mux := http.NewServeMux()

	// GET /sns/jscode2session?appid=&secret=&js_code=&grant_type=authorization_code
	mux.HandleFunc("/sns/jscode2session", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		if q.Get("appid") == "" || q.Get("secret") == "" || q.Get("grant_type") != "authorization_code" {
			_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"` + upstreamSecret + ` missing appid/secret/grant_type"}`))
			return
		}
		if openid, ok := f.openids[q.Get("js_code")]; ok {
			_, _ = w.Write([]byte(`{"openid":"` + openid + `","session_key":"sk"}`))
			return
		}
		_, _ = w.Write([]byte(`{"errcode":40029,"errmsg":"` + upstreamSecret + ` invalid js_code"}`))
	})

	// POST /cgi-bin/stable_token  body {grant_type:"client_credential", appid, secret}
	mux.HandleFunc("/cgi-bin/stable_token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			GrantType string `json:"grant_type"`
			Appid     string `json:"appid"`
			Secret    string `json:"secret"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.GrantType != "client_credential" || body.Appid == "" || body.Secret == "" {
			_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"` + upstreamSecret + ` bad stable_token request"}`))
			return
		}
		f.tokenMu.Lock()
		f.tokenFetch++
		f.tokenMu.Unlock()
		_, _ = w.Write([]byte(`{"access_token":"FAKE-TOKEN","expires_in":7200}`))
	})

	// POST /wxa/business/getuserphonenumber?access_token=  body {code}
	mux.HandleFunc("/wxa/business/getuserphonenumber", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Query().Get("access_token") == "" {
			_, _ = w.Write([]byte(`{"errcode":41001,"errmsg":"` + upstreamSecret + ` access_token missing"}`))
			return
		}
		var body struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if phone, ok := f.phones[body.Code]; ok {
			_, _ = w.Write([]byte(`{"phone_info":{"phoneNumber":"` + phone + `"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"` + upstreamSecret + ` bad phone code"}`))
	})

	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// mountLoginDeps 注入测试依赖并挂还原钩子：假微信客户端、用测试密钥构建的
// 签发器。签发与校验同一构造函数、同一密钥，与生产同源。
func mountLoginDeps(t *testing.T, wx service.WechatClient) {
	t.Helper()
	issuer, err := clientmw.NewClientMiddleware([]byte(loginTestSigningKey), time.Hour)
	if err != nil {
		t.Fatalf("构建测试签发器失败: %v", err)
	}
	loginMu.Lock()
	prevWx, prevIssuer := loginWechat, loginIssuer
	loginWechat, loginIssuer = wx, issuer
	loginMu.Unlock()
	t.Cleanup(func() {
		loginMu.Lock()
		loginWechat, loginIssuer = prevWx, prevIssuer
		loginMu.Unlock()
	})
}

// newLoginRouter 按生产形态挂 /api/client 路由（login 免认证、ping 走客户端
// JWT 中间件）；db 经中间件注入请求上下文（生产由引擎级 WithContextDb 完成）。
// 与 client.MountRoutes 同口径。
func newLoginRouter(t *testing.T, db *gorm.DB) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("db", db) })
	g := r.Group("/api/client")
	{
		g.POST("/login", Login)
		mw, err := clientmw.NewClientMiddleware([]byte(loginTestSigningKey), time.Hour)
		if err != nil {
			t.Fatalf("构建客户端 JWT 中间件失败: %v", err)
		}
		g.GET("/ping", mw.MiddlewareFunc(), Ping)
	}
	return r
}

// postLogin 发一次登录请求。
func postLogin(t *testing.T, r *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/client/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	return res
}

// decodeLoginBody 解出响应 JSON。
func decodeLoginBody(t *testing.T, res *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", res.Body.String(), err)
	}
	return body
}

// assertLoginResponse 断言登录响应的 HTTP 状态、业务码与文案，返回解码后的正文。
func assertLoginResponse(t *testing.T, res *httptest.ResponseRecorder, httpStatus, code int, msg string) map[string]any {
	t.Helper()
	if res.Code != httpStatus {
		t.Fatalf("HTTP status = %d, want %d（body: %s）", res.Code, httpStatus, res.Body.String())
	}
	body := decodeLoginBody(t, res)
	if got, _ := body["code"].(float64); int(got) != code {
		t.Fatalf("code = %v, want %d（body: %s）", body["code"], code, res.Body.String())
	}
	if body["msg"] != msg {
		t.Fatalf("msg = %v, want %q（body: %s）", body["msg"], msg, res.Body.String())
	}
	return body
}

// openidOf 联系人当前落库的 openid，未绑定为空串。
func contactOpenid(t *testing.T, db *gorm.DB, contactId int) string {
	t.Helper()
	var got customermodels.CustomerContact
	if err := db.Where("contact_id = ?", contactId).First(&got).Error; err != nil {
		t.Fatalf("load contact: %v", err)
	}
	if got.WxOpenid == nil {
		return ""
	}
	return *got.WxOpenid
}

// 分支一：openid 已绑定 → 直接登录，返回 token/contactId/customerId，
// 且签发的 token 能调通受保护的 ping（签发 → 验签 → claims 读取端到端）。
func TestLoginBoundOpenidIssuesTokenAndPings(t *testing.T) {
	db := openLoginDB(t)
	contact := seedContact(t, db, 7, "张三", "13800000001", "oBOUND-1")
	f := newFakeWechatServer(t)
	f.openids["c-bound"] = "oBOUND-1"
	mountLoginDeps(t, service.NewWechatClient("wx-test", "test-secret", f.srv.URL))
	r := newLoginRouter(t, db)

	res := postLogin(t, r, `{"code":"c-bound"}`)
	body := assertLoginResponse(t, res, http.StatusOK, http.StatusOK, "登录成功")
	token, _ := body["token"].(string)
	if token == "" {
		t.Fatalf("token 为空（body: %s）", res.Body.String())
	}
	if got, _ := body["contactId"].(float64); int(got) != contact.ContactId {
		t.Fatalf("contactId = %v, want %d", body["contactId"], contact.ContactId)
	}
	if got, _ := body["customerId"].(float64); int(got) != 7 {
		t.Fatalf("customerId = %v, want 7", body["customerId"])
	}

	req := httptest.NewRequest(http.MethodGet, "/api/client/ping", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	pingRes := httptest.NewRecorder()
	r.ServeHTTP(pingRes, req)
	if pingRes.Code != http.StatusOK {
		t.Fatalf("登录签发的 token 调 ping: want 200, got %d（%s）", pingRes.Code, pingRes.Body.String())
	}
	if !strings.Contains(pingRes.Body.String(), fmt.Sprintf(`"contact_id":%d`, contact.ContactId)) {
		t.Fatalf("ping 未回显 contact_id=%d：%s", contact.ContactId, pingRes.Body.String())
	}
}

// 分支二：未绑定且无 phoneCode → HTTP 200 + code 2001，库内不发生绑定。
func TestLoginUnboundWithoutPhoneCodeReturnsNeedPhone(t *testing.T) {
	db := openLoginDB(t)
	seedContact(t, db, 9, "李四", "13800000002", "")
	f := newFakeWechatServer(t)
	f.openids["c-new"] = "oNEW-2"
	mountLoginDeps(t, service.NewWechatClient("wx-test", "test-secret", f.srv.URL))
	r := newLoginRouter(t, db)

	res := postLogin(t, r, `{"code":"c-new"}`)
	assertLoginResponse(t, res, http.StatusOK, 2001, "请授权手机号完成绑定")

	var n int64
	if err := db.Model(&customermodels.CustomerContact{}).Where("wx_openid IS NOT NULL").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("2001 分支不应发生绑定，库内已绑定行 = %d", n)
	}
}

// 分支三：phoneCode 换出的手机号命中联系人 → 绑定 wx_openid 并登录，
// 库内写入本次 openid，token 可调 ping。
func TestLoginPhoneMatchBindsAndLogsIn(t *testing.T) {
	db := openLoginDB(t)
	contact := seedContact(t, db, 11, "王五", "13800000003", "")
	f := newFakeWechatServer(t)
	f.openids["c-bind"] = "oNEW-3"
	f.phones["pc-13800000003"] = "13800000003"
	mountLoginDeps(t, service.NewWechatClient("wx-test", "test-secret", f.srv.URL))
	r := newLoginRouter(t, db)

	res := postLogin(t, r, `{"code":"c-bind","phoneCode":"pc-13800000003"}`)
	body := assertLoginResponse(t, res, http.StatusOK, http.StatusOK, "登录成功")
	if got := contactOpenid(t, db, contact.ContactId); got != "oNEW-3" {
		t.Fatalf("wx_openid = %q, want oNEW-3（绑定未落库）", got)
	}
	if got, _ := body["contactId"].(float64); int(got) != contact.ContactId {
		t.Fatalf("contactId = %v, want %d", body["contactId"], contact.ContactId)
	}
	token, _ := body["token"].(string)
	req := httptest.NewRequest(http.MethodGet, "/api/client/ping", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	pingRes := httptest.NewRecorder()
	r.ServeHTTP(pingRes, req)
	if pingRes.Code != http.StatusOK {
		t.Fatalf("绑定后签发的 token 调 ping: want 200, got %d（%s）", pingRes.Code, pingRes.Body.String())
	}
}

// 分支四：手机号未登记 → HTTP 200 + code 2002。
func TestLoginUnregisteredPhoneReturns2002(t *testing.T) {
	db := openLoginDB(t)
	seedContact(t, db, 12, "赵六", "13800000004", "")
	f := newFakeWechatServer(t)
	f.openids["c-unknown"] = "oNEW-4"
	f.phones["pc-no-such-phone"] = "13999999999"
	mountLoginDeps(t, service.NewWechatClient("wx-test", "test-secret", f.srv.URL))
	r := newLoginRouter(t, db)

	res := postLogin(t, r, `{"code":"c-unknown","phoneCode":"pc-no-such-phone"}`)
	assertLoginResponse(t, res, http.StatusOK, 2002, "手机号未登记，请联系管理员")
}

// 分支五：手机号已绑其他 openid → HTTP 200 + code 2003，原绑定不变。
func TestLoginPhoneBoundToOtherOpenidReturns2003(t *testing.T) {
	db := openLoginDB(t)
	contact := seedContact(t, db, 13, "孙七", "13800000005", "oSOMEONE-ELSE")
	f := newFakeWechatServer(t)
	f.openids["c-x"] = "oANOTHER"
	f.phones["pc-13800000005"] = "13800000005"
	mountLoginDeps(t, service.NewWechatClient("wx-test", "test-secret", f.srv.URL))
	r := newLoginRouter(t, db)

	res := postLogin(t, r, `{"code":"c-x","phoneCode":"pc-13800000005"}`)
	assertLoginResponse(t, res, http.StatusOK, 2003, "该手机号已绑定其他微信，请联系管理员")
	if got := contactOpenid(t, db, contact.ContactId); got != "oSOMEONE-ELSE" {
		t.Fatalf("wx_openid = %q, want oSOMEONE-ELSE（原绑定被改动）", got)
	}
}

// 分支六：code2session 网络错误 → HTTP 200 + code 500 + 固定文案，
// 响应不含任何上游错误详情（连接拒绝时根本没有详情，仍按固定文案响应）。
func TestLoginWechatNetworkErrorHidesUpstreamDetail(t *testing.T) {
	db := openLoginDB(t)
	f := newFakeWechatServer(t)
	wx := service.NewWechatClient("wx-test", "test-secret", f.srv.URL)
	f.srv.Close() // 端口已关：连接拒绝，纯网络错误
	mountLoginDeps(t, wx)
	r := newLoginRouter(t, db)

	res := postLogin(t, r, `{"code":"c-netfail"}`)
	assertLoginResponse(t, res, http.StatusOK, http.StatusInternalServerError, "微信登录失败，请稍后重试")
	if strings.Contains(res.Body.String(), "127.0.0.1") || strings.Contains(res.Body.String(), "connection refused") {
		t.Fatalf("响应透传了上游详情：%s", res.Body.String())
	}
}

// 分支六（errcode 形态）：微信侧返回 errcode != 0 → 同 500 分支，
// 上游 errmsg（含标记串）只进服务端日志，不出现在响应里。
func TestLoginWechatErrorCodeHidesUpstreamDetail(t *testing.T) {
	db := openLoginDB(t)
	f := newFakeWechatServer(t)
	// c-bad 不在 openids 映射里：假微信按约定回 errcode=40029 + 上游详情。
	mountLoginDeps(t, service.NewWechatClient("wx-test", "test-secret", f.srv.URL))
	r := newLoginRouter(t, db)

	res := postLogin(t, r, `{"code":"c-bad"}`)
	assertLoginResponse(t, res, http.StatusOK, http.StatusInternalServerError, "微信登录失败，请稍后重试")
	if strings.Contains(res.Body.String(), upstreamSecret) {
		t.Fatalf("响应透传了微信错误详情：%s", res.Body.String())
	}
}

// access_token 进程内缓存：两次取手机号只调一次 stable_token
//（互斥锁 + 过期时间戳；7200 秒有效期远大于测试窗口）。
func TestWechatAccessTokenCachedPerProcess(t *testing.T) {
	f := newFakeWechatServer(t)
	f.phones["pc-a"] = "13800000006"
	f.phones["pc-b"] = "13800000007"
	wx := service.NewWechatClient("wx-test", "test-secret", f.srv.URL)

	if _, err := wx.GetPhoneNumber(context.Background(), "pc-a"); err != nil {
		t.Fatalf("第一次取手机号: %v", err)
	}
	if _, err := wx.GetPhoneNumber(context.Background(), "pc-b"); err != nil {
		t.Fatalf("第二次取手机号: %v", err)
	}
	f.tokenMu.Lock()
	n := f.tokenFetch
	f.tokenMu.Unlock()
	if n != 1 {
		t.Fatalf("stable_token 调用 %d 次, want 1（缓存未生效）", n)
	}
}
