package dto

import (
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/common/dto"
)

// 字段长度上限，与列宽一致：超限提前 422，不让 MySQL 报 Data too long 的 500。
// MaxKeyLen 的余量保证密文列（512）放得下：base64(12+len+16) ≤ 208 字符。
const (
	MaxProviderLen = 16
	MaxPurposeLen  = 255
	MaxKeyLen      = 128
)

// AccountSearch 云账号列表查询（GET /api/v1/cloud-account）：
// 只读；customerId 为 0（缺省）时不过滤列出全部，非 0 时精确过滤。
type AccountSearch struct {
	dto.Pagination `search:"-"`
	CustomerId     int `form:"customerId" search:"type:exact;column:customer_id;table:cloud_account"`
}

func (m *AccountSearch) GetNeedSearch() interface{} { return *m }

func (m *AccountSearch) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(m)
}

// AccountCreate 创建云账号请求（POST /api/v1/cloud-account）。
//
// AccessKey/SecretKey 明文仅在本次请求生命周期内使用：handler 校验后交给
// service 加密落库，之后即弃——不落日志、不进响应（PRD §5/§7）。
type AccountCreate struct {
	CustomerId int        `json:"customerId"`
	Provider   string     `json:"provider"`
	AccessKey  string     `json:"accessKey"`
	SecretKey  string     `json:"secretKey"`
	Purpose    string     `json:"purpose"`
	ExpireAt   *time.Time `json:"expireAt"`
	Status     int        `json:"status"`
}

func (s *AccountCreate) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// ToModel 校验并转为云账号模型。归一化结果写回请求结构（AccessKey/
// SecretKey 去首尾空白），调用方直接取字段传给 service 即是归一化后的值。
//
// 错误信息只含字段名，不含任何字段值（PRD §7：日志与响应都不得带出明文）。
func (s *AccountCreate) ToModel() (*models.CloudAccount, error) {
	if s.CustomerId <= 0 {
		return nil, errors.New("customerId 必填且须为正整数")
	}
	ak := strings.TrimSpace(s.AccessKey)
	sk := strings.TrimSpace(s.SecretKey)
	if ak == "" || sk == "" {
		return nil, errors.New("accessKey 与 secretKey 必填")
	}
	if len(ak) > MaxKeyLen || len(sk) > MaxKeyLen {
		return nil, errors.New("accessKey/secretKey 长度不得超过 128 字符")
	}
	s.AccessKey, s.SecretKey = ak, sk

	provider := strings.TrimSpace(s.Provider)
	if provider == "" {
		provider = "aliyun"
	}
	if len(provider) > MaxProviderLen {
		return nil, errors.New("provider 长度不得超过 16 字符")
	}
	purpose := strings.TrimSpace(s.Purpose)
	if len(purpose) > MaxPurposeLen {
		return nil, errors.New("purpose 长度不得超过 255 字符")
	}
	status := s.Status
	if status == 0 {
		status = models.AccountStatusEnabled
	} else if status != models.AccountStatusEnabled && status != models.AccountStatusDisabled {
		return nil, errors.New("status 取值须为 1（启用）或 2（停用）")
	}
	return &models.CloudAccount{
		CustomerId: s.CustomerId,
		Provider:    provider,
		Purpose:     purpose,
		ExpireAt:    s.ExpireAt,
		Status:      status,
	}, nil
}

// AccountUpdate 编辑云账号请求（PUT /api/v1/cloud-account，id 在 body）。
//
// purpose/expireAt/status 总是按 body 写入（省略 purpose 即清空，status 必填）；
// accessKey/secretKey 同时为空表示不重置，同时非空表示重置 AK/SK。
type AccountUpdate struct {
	Id        int        `json:"id"`
	Purpose   string     `json:"purpose"`
	ExpireAt  *time.Time `json:"expireAt"`
	Status    int        `json:"status"`
	AccessKey string     `json:"accessKey"`
	SecretKey string     `json:"secretKey"`
}

func (s *AccountUpdate) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// AccountUpdateFields 归一化后的可编辑字段；ResetAK/ResetSK 为空即不重置。
type AccountUpdateFields struct {
	Id       int
	Purpose  string
	ExpireAt *time.Time
	Status   int
	ResetAK  string
	ResetSK  string
}

// Validate 校验并归一化编辑请求。错误信息只含字段名，不含任何字段值。
func (s *AccountUpdate) Validate() (*AccountUpdateFields, error) {
	if s.Id <= 0 {
		return nil, errors.New("id 必填且须为正整数")
	}
	purpose := strings.TrimSpace(s.Purpose)
	if len(purpose) > MaxPurposeLen {
		return nil, errors.New("purpose 长度不得超过 255 字符")
	}
	if s.Status != models.AccountStatusEnabled && s.Status != models.AccountStatusDisabled {
		return nil, errors.New("status 取值须为 1（启用）或 2（停用）")
	}
	ak := strings.TrimSpace(s.AccessKey)
	sk := strings.TrimSpace(s.SecretKey)
	f := &AccountUpdateFields{
		Id:       s.Id,
		Purpose:  purpose,
		ExpireAt: s.ExpireAt,
		Status:   s.Status,
	}
	switch {
	case ak == "" && sk == "":
		return f, nil
	case ak != "" && sk != "":
		if len(ak) > MaxKeyLen || len(sk) > MaxKeyLen {
			return nil, errors.New("accessKey/secretKey 长度不得超过 128 字符")
		}
		f.ResetAK, f.ResetSK = ak, sk
		return f, nil
	default:
		return nil, errors.New("重置须同时提供 accessKey 与 secretKey")
	}
}

// AccountGetId 按云账号 id 查详情（GET /:id），继承 ObjectGetReq 的 Bind 与 GetId。
type AccountGetId struct {
	dto.ObjectGetReq
}

// AccountDeleteId 删除请求（DELETE /api/v1/cloud-account，id 在 body）。
type AccountDeleteId struct {
	Id int `json:"id"`
}

func (s *AccountDeleteId) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// AccountItem 脱敏响应 DTO（列表/详情共用，物理隔离）：
// 结构体不含 AkCipher/SkCipher 及任何明文字段，序列化不可能带出密文
//（PRD §5：后台展示仅末 4 位）。后续加字段时同样不得引入密文列。
type AccountItem struct {
	Id         int        `json:"id"`
	CustomerId int        `json:"customerId"`
	Provider   string     `json:"provider"`
	AkTail     string     `json:"akTail"`
	Purpose    string     `json:"purpose"`
	ExpireAt   *time.Time `json:"expireAt"`
	Status     int        `json:"status"`
}
