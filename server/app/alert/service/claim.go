// 提醒记录认领业务层（PRD F18 静默与认领，R3-3）：认领即置 claimed
// 并记认领人/时间。R3-2 的静默查询（scan.go processHit）按同对象同类型
// 存在 claimed/muted 即跳过，认领落库后后续扫描自然静默。
package service

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/alert/models"
)

// ErrRecordNotFound 提醒记录不存在（或已软删、数据范围外）。
var ErrRecordNotFound = errors.New("提醒记录不存在或无权操作")

// ErrInvalidClaim 提醒记录状态不允许认领（错误信息含当前状态）。
var ErrInvalidClaim = errors.New("提醒记录不可认领")

// claimableStatuses 可认领的初始状态：pending（待发送/发送失败重试）
// 与 sent（已发送）均允许人工认领；claimed/muted 已终态，拒绝。
var claimableStatuses = []string{models.StatusPending, models.StatusSent}

// ClaimRecord 把提醒记录认领为「已处理」：置 status=claimed、
// claimed_by=当前用户、claimed_at=now。
//
// 事务内先读后写带守卫（checklist ConfirmItem 同款三段式）：先按数据
// 权限 scope 读行，不存在/范围外统一 ErrRecordNotFound（404 口径）；
// 再校验状态，仅 pending/sent 可认领（ErrInvalidClaim → 422）；最后
// 条件更新带 WHERE status IN (pending,sent) 守卫，并发下状态已被他人
// 改动则 RowsAffected==0 视同 ErrInvalidClaim，而非静默覆盖。
func ClaimRecord(db *gorm.DB, id, userId int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var record models.AlertRecord
		if err := tx.Scopes(scope).Where("id = ?", id).First(&record).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRecordNotFound
			}
			return err
		}
		if record.Status != models.StatusPending && record.Status != models.StatusSent {
			return fmt.Errorf("%w：当前「%s」，仅「%s/%s」可认领", ErrInvalidClaim, record.Status, models.StatusPending, models.StatusSent)
		}
		res := tx.Model(&models.AlertRecord{}).Scopes(scope).
			Where("id = ? AND status IN ?", id, claimableStatuses).
			Updates(map[string]any{
				"status":     models.StatusClaimed,
				"claimed_by": userId,
				"claimed_at": time.Now(),
				"update_by":  userId,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInvalidClaim
		}
		return nil
	})
}
