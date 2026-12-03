package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"tianjixing/client-ops/app/alert/models"
	"tianjixing/client-ops/app/alert/service/dto"
	cloudmodels "tianjixing/client-ops/app/cloud/models"
	contractmodels "tianjixing/client-ops/app/contract/models"
)

// Hit 是一条扫描命中结果。ExpireAt 仅到期类事件有值，用量阈值类固定 Days=0。
type Hit struct {
	ObjectId   int
	ObjectName string
	ExpireAt   *time.Time
	Days       int
}

// ScanAll 扫描全部启用规则，幂等落库并按规则 Webhook 发送企微提醒。
// created 只统计本次新插入的行，sent 包含 pending 重试成功的次数；单条发送失败
// 保留 pending 并继续后续事件，数据库与扫描器错误则中止并返回。
func ScanAll(db *gorm.DB, now time.Time, sender WeComSender) (created, sent int, err error) {
	var rules []models.AlertRule
	if err := db.Where("status = ?", models.RuleStatusEnabled).Order("id asc").Find(&rules).Error; err != nil {
		return 0, 0, err
	}
	for _, rule := range rules {
		var hits []Hit
		switch rule.Type {
		case models.TypeResourceExpire:
			hits, err = scanResourceExpire(db, now, rule)
		case models.TypeUsageThreshold:
			hits, err = scanUsageThreshold(db, now, rule)
		case models.TypeAkExpire:
			hits, err = scanAkExpire(db, now, rule)
		case models.TypeAnnualFeeExpire:
			hits, err = scanAnnualFeeExpire(db, now, rule)
		default:
			log.Errorf("[AlertScan] 未知提醒事件类型 %q，跳过该规则", rule.Type)
			continue
		}
		if err != nil {
			return created, sent, err
		}
		for _, hit := range hits {
			wasCreated, wasSent, err := processHit(db, now, rule, hit, sender)
			if err != nil {
				return created, sent, err
			}
			if wasCreated {
				created++
			}
			if wasSent {
				sent++
			}
		}
	}
	return created, sent, nil
}

// processHit 依次执行静默检查、幂等插入与发送。既有 pending 行在配置了
// Webhook 且 sender 非 nil 时重试；其它既有状态不重复发送。
func processHit(db *gorm.DB, now time.Time, rule models.AlertRule, hit Hit, sender WeComSender) (created, sent bool, err error) {
	var silentCount int64
	if err := db.Model(&models.AlertRecord{}).
		Where("object_id = ? AND type = ? AND status IN ?", hit.ObjectId, rule.Type, []string{models.StatusClaimed, models.StatusMuted}).
		Count(&silentCount).Error; err != nil {
		return false, false, err
	}
	if silentCount > 0 {
		return false, false, nil
	}

	idemKey := fmt.Sprintf("%s:%d:%d", rule.Type, hit.ObjectId, hit.Days)
	record := models.AlertRecord{
		RuleId:     rule.Id,
		Type:       rule.Type,
		ObjectId:   hit.ObjectId,
		ObjectName: hit.ObjectName,
		IdemKey:    idemKey,
		Days:       hit.Days,
		Webhook:    rule.Webhook,
		Status:     models.StatusPending,
	}
	result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&record)
	if result.Error != nil {
		return false, false, result.Error
	}
	created = result.RowsAffected == 1
	if err := db.Where("idem_key = ?", idemKey).First(&record).Error; err != nil {
		return created, false, err
	}
	if record.Status != models.StatusPending || rule.Webhook == "" || sender == nil {
		return created, false, nil
	}
	if err := sender.Send(context.Background(), rule.Webhook, weComContent(rule.Type, hit, now)); err != nil {
		log.Errorf("[AlertScan] 提醒发送失败，保留 pending 等待下次重试：idem_key=%s, err=%v", idemKey, err)
		return created, false, nil
	}
	// I2：置 sent 带 pending 守卫——发送期间记录可能已被认领（claimed），
	// 无守卫的 Update 会把认领状态覆盖回 sent。
	if err := db.Model(&models.AlertRecord{}).
		Where("id = ? AND status = ?", record.Id, models.StatusPending).
		Update("status", models.StatusSent).Error; err != nil {
		return created, false, err
	}
	return created, true, nil
}

func scanResourceExpire(db *gorm.DB, now time.Time, rule models.AlertRule) ([]Hit, error) {
	days, err := parseRuleDays(rule.Days)
	if err != nil {
		return nil, err
	}
	var resources []cloudmodels.CloudResource
	// 只扫归属「未软删且启用」账号的资源（C1）：已删/停用账号名下
	// 资源不再产生到期提醒。子查询过滤避免 JOIN 改写资源查询语义。
	if err := db.Where("expire_at IS NOT NULL AND account_id IN (?)",
		db.Model(&cloudmodels.CloudAccount{}).
			Select("id").
			Where("deleted_at = 0 AND status = ?", cloudmodels.AccountStatusEnabled),
	).Order("id asc").Find(&resources).Error; err != nil {
		return nil, err
	}
	var hits []Hit
	for _, resource := range resources {
		hits = append(hits, buildExpireHits(resource.Id, resource.Name, resource.ExpireAt, now, days)...)
	}
	return hits, nil
}

func scanAkExpire(db *gorm.DB, now time.Time, rule models.AlertRule) ([]Hit, error) {
	days, err := parseRuleDays(rule.Days)
	if err != nil {
		return nil, err
	}
	var accounts []cloudmodels.CloudAccount
	if err := db.Where("status = ? AND expire_at IS NOT NULL", cloudmodels.AccountStatusEnabled).
		Order("id asc").Find(&accounts).Error; err != nil {
		return nil, err
	}
	var hits []Hit
	for _, account := range accounts {
		hits = append(hits, buildExpireHits(account.Id, account.Purpose, account.ExpireAt, now, days)...)
	}
	return hits, nil
}

func scanAnnualFeeExpire(db *gorm.DB, now time.Time, rule models.AlertRule) ([]Hit, error) {
	days, err := parseRuleDays(rule.Days)
	if err != nil {
		return nil, err
	}
	var contracts []contractmodels.Contract
	if err := db.Where("annual_fee_due IS NOT NULL").Order("contract_id asc").Find(&contracts).Error; err != nil {
		return nil, err
	}
	var hits []Hit
	for _, contract := range contracts {
		hits = append(hits, buildExpireHits(contract.ContractId, contract.ContractName, contract.AnnualFeeDue, now, days)...)
	}
	return hits, nil
}

// scanUsageThreshold 聚合当前资源快照中的月成本（CostPrice 本身即云厂商当月费用），
// 严格超过阈值的账号命中；档位与幂等键中的 days 固定为 0。
//
// 只统计归属「未软删且启用」账号的资源：软删/停用账号的用量不参与聚合，
// 也不再逐行回查账号与客户（C1：软删账号曾让整轮扫描中止）。
func scanUsageThreshold(db *gorm.DB, now time.Time, rule models.AlertRule) ([]Hit, error) {
	_ = now
	var totals []struct {
		AccountId int     `gorm:"column:account_id"`
		Total     float64 `gorm:"column:total"`
		Company   string  `gorm:"column:company_name"`
		Purpose   string  `gorm:"column:purpose"`
	}
	if err := db.Table("cloud_resource").
		Select("cloud_resource.account_id, SUM(cloud_resource.cost_price) AS total, customer.company_name, cloud_account.purpose").
		Joins("JOIN cloud_account ON cloud_account.id = cloud_resource.account_id AND cloud_account.deleted_at = 0 AND cloud_account.status = ?", cloudmodels.AccountStatusEnabled).
		Joins("JOIN customer ON customer.customer_id = cloud_account.customer_id AND customer.deleted_at = 0").
		Where("cloud_resource.deleted_at = 0").
		Group("cloud_resource.account_id, customer.company_name, cloud_account.purpose").
		Having("SUM(cloud_resource.cost_price) > ?", rule.UsageThreshold).
		Order("cloud_resource.account_id asc").
		Scan(&totals).Error; err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(totals))
	for _, total := range totals {
		hits = append(hits, Hit{
			ObjectId:   total.AccountId,
			ObjectName: fmt.Sprintf("%s/%s", total.Company, total.Purpose),
			Days:       0,
		})
	}
	return hits, nil
}

func parseRuleDays(raw string) ([]int, error) {
	if err := dto.ValidateDays(raw); err != nil {
		return nil, err
	}
	var days []int
	if err := json.Unmarshal([]byte(raw), &days); err != nil {
		return nil, err
	}
	return days, nil
}

// buildExpireHits 统一使用 time.Local 做档位判定。每对象每次扫描只取
// 满足条件的最小档位（I1）：首入窗口连发多档会造成同一事件一次提醒多遍，
// 剩 5 天命中 [7,30] 只取 7，已过期命中 [1,7,30] 只取 1；Days 严格递增，
// 首个满足 `expire_at - now <= day` 的即最小档位。
func buildExpireHits(objectId int, objectName string, expireAt *time.Time, now time.Time, days []int) []Hit {
	if expireAt == nil {
		return nil
	}
	localNow := now.In(time.Local)
	localExpire := expireAt.In(time.Local)
	remaining := localExpire.Sub(localNow)
	for _, day := range days {
		if remaining <= time.Duration(day)*24*time.Hour {
			return []Hit{{ObjectId: objectId, ObjectName: objectName, ExpireAt: expireAt, Days: day}}
		}
	}
	return nil
}

func weComContent(typeName string, hit Hit, now time.Time) string {
	if typeName == models.TypeUsageThreshold {
		return fmt.Sprintf("【用量提醒】\n> 对象：%s\n> 档位：已超阈值\n> 后台认领：提醒管理-认领", hit.ObjectName)
	}
	timing := fmt.Sprintf("%d 天后到期", hit.Days)
	expireDate := ""
	if hit.ExpireAt != nil {
		localExpire := hit.ExpireAt.In(time.Local)
		expireDate = localExpire.Format("2006-01-02")
		if localExpire.Before(now.In(time.Local)) {
			// 已过期的整天数向上取整，不足一天也按一天计，避免显示“已过期 0 天”。
			overdueDays := int(math.Ceil(now.In(time.Local).Sub(localExpire).Hours() / 24))
			timing = fmt.Sprintf("已过期 %d 天", overdueDays)
		}
	}
	return fmt.Sprintf("【到期提醒】\n> 对象：%s\n> 档位：%s\n> 到期日：%s\n> 后台认领：提醒管理-认领",
		hit.ObjectName, timing, expireDate)
}
