// Package service 云账号业务层（PRD F12）：AES-GCM 加密落库、脱敏查询、软删。
// 本文件为云资源同步（PRD F13）：SyncAll 遍历启用账号，凭据解密后交
// Provider 拉取资源并 upsert 落库。
package service

import (
	"context"
	"errors"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/provider"
)

// SyncAll 遍历 status=1 的云账号执行同步（F13）：解密凭据 → ListResources
// → GetBilling 补成本价 → UpsertResources。
//
// 容错口径（简报钉死）：主密钥缺失/解密失败、ListResources 报错（网络、
// AK 被吊销等）都只记 ERROR 日志并跳过该账号，不中断整体——一个客户的
// 凭据坏了不能拖死其他客户的同步。日志只含账号 id 与错误信息，绝不带
// 凭据明文或密文（PRD §5）。数据库层面的错误（查账号、upsert）是真实
// 故障，返回 err 由 cron 任务上报。
//
// 单账号成本价补齐：ListResources 列表接口不返回计费信息，逐资源调
// GetBilling（首版不可得时返回 0 不报错，见 provider 接口注释）。
// R2 只落地阿里云实现，所有启用账号统一用传入的 p 同步；多云按
// account.Provider 分派 Provider 是后续迭代的事。
func SyncAll(db *gorm.DB, p provider.CloudProvider) error {
	var accounts []models.CloudAccount
	if err := db.Where("status = ?", models.AccountStatusEnabled).
		Find(&accounts).Error; err != nil {
		return err
	}
	ctx := context.Background()
	for i := range accounts {
		// 主密钥每账号读一次环境变量（不缓存，运维热改即时生效，同 F12 口径）。
		key, err := AKMasterKey()
		if err != nil {
			log.Errorf("[CloudSync] 账号 %d 同步跳过：%v", accounts[i].Id, err)
			continue
		}
		enc, err := NewEncryptor(key)
		if err != nil {
			log.Errorf("[CloudSync] 账号 %d 同步跳过：主密钥不合法（%v）", accounts[i].Id, err)
			continue
		}
		ak, err := enc.Decrypt(accounts[i].AkCipher)
		if err != nil {
			log.Errorf("[CloudSync] 账号 %d 同步跳过：AK 解密失败（%v）", accounts[i].Id, err)
			continue
		}
		sk, err := enc.Decrypt(accounts[i].SkCipher)
		if err != nil {
			log.Errorf("[CloudSync] 账号 %d 同步跳过：SK 解密失败（%v）", accounts[i].Id, err)
			continue
		}
		cred := provider.Credential{AccessKeyId: ak, AccessKeySecret: sk}
		resources, err := p.ListResources(ctx, cred)
		if err != nil {
			log.Errorf("[CloudSync] 账号 %d 同步跳过：拉取资源失败（%v）", accounts[i].Id, err)
			continue
		}
		// GetBilling 失败只记日志、成本价留 0，不丢整个账号的清单。
		for j := range resources {
			cost, err := p.GetBilling(ctx, cred, resources[j])
			if err != nil {
				log.Errorf("[CloudSync] 账号 %d 资源 %s 成本价查询失败，置 0（%v）",
					accounts[i].Id, resources[j].InstanceId, err)
				continue
			}
			resources[j].CostPrice = cost
		}
		if err := UpsertResources(db, accounts[i].Id, resources); err != nil {
			return err
		}
	}
	return nil
}

// ErrEmptyAccountId 防御：云资源必须归属一个云账号，account_id=0 的行
// 没有归属方，写进去就是数据污染。
var ErrEmptyAccountId = errors.New("云资源必须归属有效云账号（accountId > 0）")

// UpsertResources 按唯一键 (account_id, instance_id) upsert 一批资源：
// 新实例插入（sale_price 落默认 0，R2-11 后台手工设置），已有实例只更新
// name/region/spec/expire_at/cost_price——sale_price、provider、type 与
// 审计列都不在更新集里，已手工设置的售价不会被同步覆盖（简报钉死）。
func UpsertResources(db *gorm.DB, accountId int, resources []provider.Resource) error {
	if accountId <= 0 {
		return ErrEmptyAccountId
	}
	if len(resources) == 0 {
		return nil
	}
	rows := make([]models.CloudResource, 0, len(resources))
	for _, r := range resources {
		rows = append(rows, models.CloudResource{
			AccountId:  accountId,
			Provider:   r.Provider,
			Type:       r.Type,
			InstanceId: r.InstanceId,
			Name:       r.Name,
			Region:     r.Region,
			Spec:       r.Spec,
			ExpireAt:   r.ExpireAt,
			CostPrice:  r.CostPrice,
		})
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "account_id"}, {Name: "instance_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "region", "spec", "expire_at", "cost_price"}),
	}).Create(&rows).Error
}
