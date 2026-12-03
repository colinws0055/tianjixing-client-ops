package dto

import (
	"errors"
	"time"

	"github.com/gin-gonic/gin"

	"tianjixing/client-ops/common/dto"
)

// ResourceSearch 云资源内部列表查询（GET /api/v1/cloud-resource）：
// type 直过滤资源表；customerId 经 cloud_account 联表过滤——资源表只有
// account_id，客户归属在云账号上。联表选 search tag 的 left 写法
//（server/AGENTS.md DTO 节的仓库约定），MakeCondition 统一拼装，
// service 层零额外分支，是最小侵入方案。
type ResourceSearch struct {
	dto.Pagination `search:"-"`
	Type           string `form:"type" search:"type:exact;column:type;table:cloud_resource"`
	CustomerJoin   `search:"type:left;on:id:account_id;table:cloud_resource;join:cloud_account"`
}

// CustomerJoin customerId 过滤的联表声明：生成
// LEFT JOIN cloud_account ON cloud_account.id = cloud_resource.account_id，
// 条件列 customer_id 落在 cloud_account 上。customerId 为 0（缺省）时
// core 的 search 解析对零值字段直接跳过，整个联表不参与查询。联表不排除
// 已软删的云账号行——资源行本身未删，客户归属仍成立，按客户过滤仍应可见。
type CustomerJoin struct {
	CustomerId int `form:"customerId" search:"type:exact;column:customer_id;table:cloud_account"`
}

func (m *ResourceSearch) GetNeedSearch() interface{} { return *m }

func (m *ResourceSearch) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(m)
}

// ResourcePriceSet 售价设置请求（PUT /api/v1/cloud-resource/price）。
// 请求体不含任何凭据，操作日志照常记录。
type ResourcePriceSet struct {
	ResourceId int     `json:"resourceId"`
	SalePrice  float64 `json:"salePrice"`
}

func (s *ResourcePriceSet) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// Validate salePrice ≥ 0（负数 422，简报钉死）、resourceId 必为正整数。
func (s *ResourcePriceSet) Validate() error {
	if s.ResourceId <= 0 {
		return errors.New("resourceId 必填且须为正整数")
	}
	if s.SalePrice < 0 {
		return errors.New("salePrice 不能为负数")
	}
	return nil
}

// ResourceItem 内部响应 DTO（F14 费用双价）：含成本/售价/差价。
//
// 红线锚点（PRD §5）：本类型只服务 /api/v1/* 内部接口；客户侧（R2-8）
// 用独立的 ClientResourceItem（无任何成本字段），两者是独立类型、
// 不得混用或互相嵌入。Margin = SalePrice - CostPrice，由 service 层计算。
// DeepLink 为控制台跳转链接（F15，字典可配置，缺失回落内置默认映射）。
type ResourceItem struct {
	Id         int        `json:"id"`
	AccountId  int        `json:"accountId"`
	Provider   string     `json:"provider"`
	Type       string     `json:"type"`
	InstanceId string     `json:"instanceId"`
	Name       string     `json:"name"`
	Region     string     `json:"region"`
	Spec       string     `json:"spec"`
	ExpireAt   *time.Time `json:"expireAt"`
	CostPrice  float64    `json:"costPrice"`
	SalePrice  float64    `json:"salePrice"`
	Margin     float64    `json:"margin"`
	DeepLink   string     `json:"deepLink"`
}
