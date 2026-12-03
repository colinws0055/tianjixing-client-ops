// F11 费用（R2-8）：小程序客户端名下云资源费用列表——只下发售价。
// 本文件是 PRD §5 成本保密红线在客户端模块的直接落点：DTO 为客户端
// 模块自持的独立类型（与内部 cloud/service/dto.ResourceItem 物理隔离，
// 互不嵌入），任何成本/差价只允许出现在 /api/v1/* 内部接口。

package apis

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	cloudmodels "tianjixing/client-ops/app/cloud/models"
)

// ClientResourceItem 客户端资源费用行（F11 费用接口契约，逐字）：
// 只含这五个字段。成本保密红线（PRD §5）：本类型与内部
// cloud/service/dto.ResourceItem（含 CostPrice/Margin）是物理隔离的
// 两个类型，不互相嵌入、不混用——成本字段在这里没有对应字段，将来
// 加进来会被 cloud_test.go 的键集白名单钉子打红。
type ClientResourceItem struct {
	ResourceId int    `json:"resourceId"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	// ExpireAt 到期日（可空字符串，RFC3339）：无到期日概念的资源
	//（如按量付费 OSS Bucket）为 null。
	ExpireAt  *string `json:"expireAt"`
	SalePrice float64 `json:"salePrice"`
}

// clientCloudResourceScope 客户端资源归属 scope：资源所属云账号的
// customer_id 须等于登录客户，且云账号启用。归属链与软删口径参照
// checklist.go 的 clientItemScope：子查询是原生 SQL，不经模型的语句
// 构建器，cloud_account 的软删条件必须显式写 deleted_at = 0；启用
// 过滤用 cloudmodels.AccountStatusEnabled 常量，不写魔数。
func clientCloudResourceScope(customerId int) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(
			"account_id IN (SELECT id FROM cloud_account WHERE customer_id = ? AND status = ? AND deleted_at = 0)",
			customerId, cloudmodels.AccountStatusEnabled,
		)
	}
}

// ListCloudResources 名下云资源费用列表（F11 费用，仅售价）。
//
//	GET /api/client/cloud-resources
//	→ {code:200, list:[{resourceId, name, type, expireAt, salePrice}]}
//
// 归属链 claims.CustomerID → cloud_account（启用、未软删）→
// cloud_resource；资源行本身的软删由模型自动排除。回执元素为
// ClientResourceItem——物理上无成本字段（PRD §5 红线）。名下无资源
// 返回空数组而非 null。
func ListCloudResources(c *gin.Context) {
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	var resources []cloudmodels.CloudResource
	if err := db.Scopes(clientCloudResourceScope(int(claims.CustomerID))).
		Order("id asc").Find(&resources).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}
	list := make([]ClientResourceItem, 0, len(resources))
	for _, r := range resources {
		var expireAt *string
		if r.ExpireAt != nil {
			formatted := r.ExpireAt.Format(time.RFC3339)
			expireAt = &formatted
		}
		list = append(list, ClientResourceItem{
			ResourceId: r.Id,
			Name:       r.Name,
			Type:       r.Type,
			ExpireAt:   expireAt,
			SalePrice:  r.SalePrice,
		})
	}
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "list": list})
}
