// Package service 客户端（微信小程序）业务层：微信 API 客户端与登录绑定
// 编排。不接触 gin.Context（分层约定），依赖一律由调用方注入。
package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultWechatBaseURL 微信 API 基地址，extend.wechat.baseUrl 缺省时使用。
const DefaultWechatBaseURL = "https://api.weixin.qq.com"

// wechatHTTPTimeout 单次微信 API 调用的 HTTP 超时。登录同步等待结果，
// 取值远小于服务端整体写超时，避免把登录请求顶到网关超时。
const wechatHTTPTimeout = 10 * time.Second

// wechatTokenRefreshLead access_token 提前刷新量（计划裁决：互斥锁 +
// 过期时间戳，过期前 5 分钟即重新获取，避免拿临期 token 出门）。
const wechatTokenRefreshLead = 5 * time.Minute

// ErrWechatNotConfigured 微信凭据未配置（extend.wechat.appid/secret 为空）。
// 属部署缺配置而非客户端错误：登录侧折叠进「微信登录失败」分支响应，
// 详情只进服务端日志，并且不发起任何对外请求。
var ErrWechatNotConfigured = errors.New("微信小程序凭据未配置（extend.wechat.appid/secret）")

// WechatClient 微信服务端交互的最小接口，登录编排只依赖这两个能力。
// 生产用 NewWechatClient 的 HTTP 实现，测试注入指向 httptest 假微信的
// 同一实现（baseUrl 可配）。
type WechatClient interface {
	// Code2Session 小程序登录 code 换 openid（jscode2session）。
	Code2Session(ctx context.Context, code string) (string, error)
	// GetPhoneNumber 手机号授权 code 换手机号（getuserphonenumber，需 access_token）。
	GetPhoneNumber(ctx context.Context, phoneCode string) (string, error)
}

// HttpWechatClient 微信 API 直连实现（不引第三方 SDK）。
// access_token 进程内缓存：互斥锁保护，过期前 wechatTokenRefreshLead 刷新。
type HttpWechatClient struct {
	appid  string
	secret string
	base   string
	client *http.Client

	mu            sync.Mutex
	accessToken   string
	tokenExpireAt time.Time
}

// NewWechatClient 构建微信客户端。baseURL 为空时取 DefaultWechatBaseURL，
// 结尾斜杠剥掉（路径拼接统一不带）。
func NewWechatClient(appid, secret, baseURL string) *HttpWechatClient {
	if baseURL == "" {
		baseURL = DefaultWechatBaseURL
	}
	return &HttpWechatClient{
		appid:  appid,
		secret: secret,
		base:   strings.TrimSuffix(baseURL, "/"),
		client: &http.Client{Timeout: wechatHTTPTimeout},
	}
}

// configured 微信凭据是否已配置。未配置时两个换号方法一律直接拒绝，
// 不发起任何对外请求——这是「缺配置失败关闭」的第一道闸。
func (w *HttpWechatClient) configured() bool {
	return w.appid != "" && w.secret != ""
}

// Code2Session 调 jscode2session 用登录 code 换 openid。
//
// 微信约定：GET /sns/jscode2session?appid=&secret=&js_code=&grant_type=authorization_code，
// 成功响应 {openid, session_key}；失败 HTTP 200 + {errcode != 0, errmsg}。
// session_key 本服务端不用（不做微信侧会话），只取 openid。
func (w *HttpWechatClient) Code2Session(ctx context.Context, code string) (string, error) {
	if !w.configured() {
		return "", ErrWechatNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.base+"/sns/jscode2session", nil)
	if err != nil {
		return "", err
	}
	q := req.URL.Query()
	q.Set("appid", w.appid)
	q.Set("secret", w.secret)
	q.Set("js_code", code)
	q.Set("grant_type", "authorization_code")
	req.URL.RawQuery = q.Encode()

	var payload struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := w.do(req, &payload); err != nil {
		return "", fmt.Errorf("jscode2session: %w", err)
	}
	if payload.ErrCode != 0 {
		return "", fmt.Errorf("jscode2session: errcode=%d, errmsg=%s", payload.ErrCode, payload.ErrMsg)
	}
	if payload.OpenID == "" {
		return "", errors.New("jscode2session: 响应缺 openid")
	}
	return payload.OpenID, nil
}

// GetPhoneNumber 调 getuserphonenumber 用手机号授权 code 换手机号。
//
// 微信约定：POST /wxa/business/getuserphonenumber?access_token=...，
// body {"code": phoneCode}，成功响应 {phone_info: {phoneNumber}}。
// access_token 由 accessToken 内部获取与缓存。
func (w *HttpWechatClient) GetPhoneNumber(ctx context.Context, phoneCode string) (string, error) {
	if !w.configured() {
		return "", ErrWechatNotConfigured
	}
	tok, err := w.fetchAccessToken(ctx)
	if err != nil {
		return "", err
	}

	body, err := json.Marshal(map[string]string{"code": phoneCode})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.base+"/wxa/business/getuserphonenumber", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	q := req.URL.Query()
	q.Set("access_token", tok)
	req.URL.RawQuery = q.Encode()

	var payload struct {
		ErrCode   int    `json:"errcode"`
		ErrMsg    string `json:"errmsg"`
		PhoneInfo struct {
			PhoneNumber string `json:"phoneNumber"`
		} `json:"phone_info"`
	}
	if err := w.do(req, &payload); err != nil {
		return "", fmt.Errorf("getuserphonenumber: %w", err)
	}
	if payload.ErrCode != 0 {
		return "", fmt.Errorf("getuserphonenumber: errcode=%d, errmsg=%s", payload.ErrCode, payload.ErrMsg)
	}
	if payload.PhoneInfo.PhoneNumber == "" {
		return "", errors.New("getuserphonenumber: 响应缺 phone_info.phoneNumber")
	}
	return payload.PhoneInfo.PhoneNumber, nil
}

// fetchAccessToken 取 access_token，带进程内缓存（计划裁决的实现位置）。
//
// stable_token 接口：POST /cgi-bin/stable_token，
// body {"grant_type":"client_credential","appid":...,"secret":...}，
// 成功响应 {access_token, expires_in}。互斥锁串行化取号：并发请求只会
// 触发一次外呼；有效期内（留 5 分钟提前量）直接回缓存值。
func (w *HttpWechatClient) fetchAccessToken(ctx context.Context) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.accessToken != "" && time.Now().Before(w.tokenExpireAt.Add(-wechatTokenRefreshLead)) {
		return w.accessToken, nil
	}

	body, err := json.Marshal(map[string]string{
		"grant_type": "client_credential",
		"appid":      w.appid,
		"secret":     w.secret,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.base+"/cgi-bin/stable_token", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := w.do(req, &payload); err != nil {
		return "", fmt.Errorf("stable_token: %w", err)
	}
	if payload.ErrCode != 0 {
		return "", fmt.Errorf("stable_token: errcode=%d, errmsg=%s", payload.ErrCode, payload.ErrMsg)
	}
	if payload.AccessToken == "" {
		return "", errors.New("stable_token: 响应缺 access_token")
	}
	w.accessToken = payload.AccessToken
	w.tokenExpireAt = time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	return w.accessToken, nil
}

// do 发出请求并把 JSON 响应解进 out。HTTP 非 200 或响应体不是合法 JSON
// 都算失败；读取上限 1MB，微信响应远小于此。
func (w *HttpWechatClient) do(req *http.Request, out interface{}) error {
	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("响应不是合法 JSON: %w", err)
	}
	return nil
}
