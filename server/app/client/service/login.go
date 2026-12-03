package service

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/customer/models"
)

// LoginOutcome 登录编排的分支结果，与登录接口的响应形态一一对应。
type LoginOutcome int

const (
	// LoginOK 登录成功：openid 已绑定直接登录，或手机号匹配自动绑定后登录。
	LoginOK LoginOutcome = iota
	// LoginNeedPhone openid 未绑定且未带 phoneCode（响应 code 2001）。
	LoginNeedPhone
	// LoginPhoneUnregistered phoneCode 换出的手机号未登记（响应 code 2002）。
	LoginPhoneUnregistered
	// LoginPhoneTaken 手机号已绑定其他 openid，或并发绑定冲突（响应 code 2003）。
	LoginPhoneTaken
	// LoginWechatFailed 微信侧调用失败（响应 HTTP 200 + code 500，固定文案）。
	LoginWechatFailed
	// LoginInternal 内部故障（DB 等）。与微信失败分开：HTTP 500，不冒充微信错误。
	LoginInternal
)

// LoginResult 登录编排结果。
type LoginResult struct {
	Outcome LoginOutcome
	// Contact LoginOK 时命中/绑定的联系人，含 ContactID/CustomerID/WxOpenid。
	Contact *models.CustomerContact
	// Cause 微信侧或内部故障的原始错误，只进服务端日志，绝不进响应。
	Cause error
}

// LoginOrBind 登录与绑定编排（R2-6，接口决策的六分支）：
//
//  1. code2session 换 openid，失败即微信失败分支；
//  2. openid 已绑定活联系人 → 直接登录；
//  3. 未绑定且未带 phoneCode → 2001 分支（请授权手机号完成绑定）；
//  4. phoneCode 换手机号，失败即微信失败分支；
//  5. 手机号未登记 → 2002；已绑其他 openid → 2003；
//  6. 未绑定的联系人走条件 UPDATE 守卫绑定（事务内、仅 wx_openid 为空
//     时写入，RowsAffected == 0 即并发绑定冲突，按计划裁决归入 2003），
//     绑定成功后登录。
//
// 查询显式带 deleted_at = 0：运行时模型的软删列是毫秒标记而非
// gorm.DeletedAt，gorm 不会自动排除软删行（与 app/customer/service
// 同口径），软删联系人不可登录、不可再被匹配。
func LoginOrBind(ctx context.Context, db *gorm.DB, wx WechatClient, code, phoneCode string) LoginResult {
	db = db.WithContext(ctx)

	openid, err := wx.Code2Session(ctx, code)
	if err != nil {
		return LoginResult{Outcome: LoginWechatFailed, Cause: err}
	}

	contact, err := findByOpenid(db, openid)
	if err != nil {
		return LoginResult{Outcome: LoginInternal, Cause: err}
	}
	if contact != nil {
		return LoginResult{Outcome: LoginOK, Contact: contact}
	}

	if phoneCode == "" {
		return LoginResult{Outcome: LoginNeedPhone}
	}

	phone, err := wx.GetPhoneNumber(ctx, phoneCode)
	if err != nil {
		return LoginResult{Outcome: LoginWechatFailed, Cause: err}
	}

	byPhone, err := findByPhone(db, phone)
	if err != nil {
		return LoginResult{Outcome: LoginInternal, Cause: err}
	}
	if byPhone == nil {
		return LoginResult{Outcome: LoginPhoneUnregistered}
	}

	// 读到的行已绑到本次 openid（读与更新之间被同 openid 并发绑定的自愈
	// 路径）：与已绑定直接登录等价，幂等放行。
	if bound, ok := openidOf(byPhone); ok && bound == openid {
		return LoginResult{Outcome: LoginOK, Contact: byPhone}
	}
	// 已绑其他微信：2003，不动原绑定（self 情形已在上方放行）。
	if _, ok := openidOf(byPhone); ok {
		return LoginResult{Outcome: LoginPhoneTaken}
	}

	affected, err := bindOpenid(db, byPhone.ContactId, openid)
	if err != nil {
		return LoginResult{Outcome: LoginInternal, Cause: err}
	}
	if affected == 0 {
		// 条件 UPDATE 守卫拦截：另一请求已把该手机号绑给其他 openid
		//（并发绑定冲突，计划裁决归 2003）。用户重试时第 2 步的 openid
		// 查询会直接命中，自愈。
		return LoginResult{Outcome: LoginPhoneTaken}
	}
	bound := *byPhone
	bound.WxOpenid = &openid
	return LoginResult{Outcome: LoginOK, Contact: &bound}
}

// openidOf 读联系人的已绑 openid；未绑定（NULL 或空串）返回 ok=false。
func openidOf(c *models.CustomerContact) (string, bool) {
	if c.WxOpenid == nil || *c.WxOpenid == "" {
		return "", false
	}
	return *c.WxOpenid, true
}

// findByOpenid 按已绑 openid 找活联系人，找不到返回 (nil, nil)。
func findByOpenid(db *gorm.DB, openid string) (*models.CustomerContact, error) {
	var c models.CustomerContact
	err := db.Where("wx_openid = ? AND deleted_at = 0", openid).First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

// findByPhone 按手机号找活联系人（全库唯一，唯一索引兜底），找不到返回
// (nil, nil)。
func findByPhone(db *gorm.DB, phone string) (*models.CustomerContact, error) {
	var c models.CustomerContact
	err := db.Where("phone = ? AND deleted_at = 0", phone).First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

// bindOpenid 绑定守卫（计划裁决）：事务内的条件 UPDATE，仅当 wx_openid
// 为空（NULL 或空串）时写入，返回 RowsAffected。
// 1 = 绑定成功；0 = 并发绑定冲突（另一请求先绑了该手机号）。
//
// 守卫按裁决原文不含 deleted_at：读到行后联系人被软删的窗口内会把
// openid 写到软删行上——该行随 deleted_at 一起参与唯一索引，不占用
// 新行的键；下一次真实登录的 openid 查询带 deleted_at = 0，不会再命中
// 它。同一 openid 并发绑定两个手机号撞唯一索引时返回错误（走内部
// 故障分支），重试后 openid 查询直接命中，自愈。
func bindOpenid(db *gorm.DB, contactId int, openid string) (int64, error) {
	var affected int64
	err := db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&models.CustomerContact{}).
			Where("contact_id = ? AND (wx_openid = '' OR wx_openid IS NULL)", contactId).
			Update("wx_openid", openid)
		affected = res.RowsAffected
		return res.Error
	})
	return affected, err
}
