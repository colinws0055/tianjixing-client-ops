// 云资源内部接口业务层（PRD F14 费用双价，R2-11）：内部列表（含成本/
// 售价/差价）与售价设置。成本字段只出现在本层产出的内部 DTO（ResourceItem），
// 客户侧（R2-8）用独立的 ClientResourceItem，永不带成本（PRD §5 红线）。
package service

import (
	"errors"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"gorm.io/gorm"

	auditservice "tianjixing/client-ops/app/audit/service"
	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/provider"
	"tianjixing/client-ops/app/cloud/service/dto"
	cdto "tianjixing/client-ops/common/dto"
)

// ErrResourceNotFound 云资源不存在（或已软删、数据范围外）。
var ErrResourceNotFound = errors.New("云资源不存在或无权操作")

// ListResources 内部列表（F14）：type/customerId 过滤由 ResourceSearch
// 的 search tag 声明（customerId 经 cloud_account 联表），数据权限 scope
// 叠加在资源表上。返回含成本/售价/差价的 ResourceItem。
func ListResources(db *gorm.DB, req *dto.ResourceSearch, scope func(*gorm.DB) *gorm.DB) ([]dto.ResourceItem, int64, error) {
	var rows []models.CloudResource
	var count int64
	err := db.Model(&models.CloudResource{}).
		Scopes(
			cdto.MakeCondition(req.GetNeedSearch()),
			cdto.Paginate(req.GetPageSize(), req.GetPageIndex()),
			scope,
		).
		Find(&rows).Limit(-1).Offset(-1).Count(&count).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, err
	}
	out := make([]dto.ResourceItem, 0, len(rows))
	for i := range rows {
		out = append(out, toResourceItem(db, &rows[i]))
	}
	return out, count, nil
}

// SetResourcePrice 只改 sale_price（计划裁决）：条件 UPDATE 带 id + 数据
// 权限守卫，RowsAffected==0 视同不存在（ErrResourceNotFound → 404）。
// update_by 是审计列（谁设置的售价），同步 upsert 不碰它。落库后回读
// 更新行返回（差价按新售价算）。
//
// RowsAffected==0 只剩三种情形：不存在、已软删、数据范围外——恰为守卫
// 意图。同值设置不会误触 404：ModelTime.UpdatedAt 是 GORM 约定的
// autoUpdateTime 字段，Updates(map) 每次都自动把 updated_at=now 追加进
// SET（gorm callbacks/update.go 的 map 分支；SkipHooks 即 UpdateColumns
// 才跳过），MySQL 按变化行计数也恒得 RowsAffected≥1，与 SQLite 一致；
// 残余窗口只有两次相同请求撞进同一毫秒（updated_at 列为 datetime(3)），
// 实际不可达。改用 UpdateColumns/裸 SQL 会绕过该追加、真正打开 404
// 窗口——apis.TestResourcePriceSetSameValueReturnsOK 把这一行为钉死。
func SetResourcePrice(db *gorm.DB, resourceId int, salePrice float64, updateBy int, scope func(*gorm.DB) *gorm.DB) (*dto.ResourceItem, error) {
	var old models.CloudResource
	if err := db.Scopes(scope).Where("id = ?", resourceId).First(&old).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrResourceNotFound
		}
		return nil, err
	}
	res := db.Scopes(scope).Model(&models.CloudResource{}).
		Where("id = ?", resourceId).
		Updates(map[string]any{
			"sale_price": salePrice,
			"update_by":  updateBy,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrResourceNotFound
	}
	var row models.CloudResource
	if err := db.Scopes(scope).Where("id = ?", resourceId).First(&row).Error; err != nil {
		return nil, err
	}
	item := toResourceItem(db, &row)
	if err := auditservice.Record(db, auditservice.EventPriceSet, updateBy, "cloud_resource", resourceId, old.SalePrice, salePrice); err != nil {
		log.Errorf("操作审计写入失败 event=%s objectId=%d: %v", auditservice.EventPriceSet, resourceId, err)
	}
	return &item, nil
}

// toResourceItem 模型 → 内部 DTO：Margin = SalePrice - CostPrice；
// DeepLink 由 DeepLink 查 sys_dict 模板填充（F15，缺失回落内置默认）。
// 每行一次字典查询：列表页行数有限、字典表极小，不值得为省这点查询
// 引入批量预取的复杂度。
func toResourceItem(db *gorm.DB, m *models.CloudResource) dto.ResourceItem {
	return dto.ResourceItem{
		Id:         m.Id,
		AccountId:  m.AccountId,
		Provider:   m.Provider,
		Type:       m.Type,
		InstanceId: m.InstanceId,
		Name:       m.Name,
		Region:     m.Region,
		Spec:       m.Spec,
		ExpireAt:   m.ExpireAt,
		CostPrice:  m.CostPrice,
		SalePrice:  m.SalePrice,
		Margin:     m.SalePrice - m.CostPrice,
		DeepLink:   DeepLink(db, toProviderResource(m)),
	}
}

// toProviderResource 模型行 → provider.Resource（DeepLink 的入参形状，
// 与同步任务落库时的表示同构）。
func toProviderResource(m *models.CloudResource) provider.Resource {
	return provider.Resource{
		Provider:   m.Provider,
		Type:       m.Type,
		InstanceId: m.InstanceId,
		Name:       m.Name,
		Region:     m.Region,
		Spec:       m.Spec,
		ExpireAt:   m.ExpireAt,
		CostPrice:  m.CostPrice,
	}
}
