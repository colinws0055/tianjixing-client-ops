package service

import (
	"errors"
	"fmt"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"gorm.io/gorm"

	auditservice "tianjixing/client-ops/app/audit/service"
	"tianjixing/client-ops/app/checklist/models"
)

// ErrItemNotFound 清单项不存在（或无权操作）。
var ErrItemNotFound = errors.New("清单项不存在或无权操作")

// ErrInvalidStatus 清单项状态不允许此操作（错误信息含当前状态）。
var ErrInvalidStatus = errors.New("清单项状态不允许此操作")

// ConfirmItem 把「已收集」的清单项确认为「已确认」（F9 三态的最后一步）。
//
// 仅已收集 → 已确认合法；未收集或已确认一律拒绝（ErrInvalidStatus）。
// userId 为内部操作人；客户确认传 0。scope 为数据权限过滤，与列表接口一致：
// 数据范围外的项视同不存在（ErrItemNotFound）。条件更新带上原状态作守卫，
// 并发下状态已被他人改动则拒绝而非静默覆盖。
func ConfirmItem(db *gorm.DB, itemId, userId int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var item models.ChecklistItem
		if err := tx.Scopes(scope).Where("id = ?", itemId).First(&item).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrItemNotFound
			}
			return err
		}
		if item.Status != models.StatusCollected {
			return fmt.Errorf("%w：当前「%s」，仅「%s」可确认", ErrInvalidStatus, item.Status, models.StatusCollected)
		}
		res := tx.Model(&models.ChecklistItem{}).Scopes(scope).
			Where("id = ? AND status = ?", itemId, models.StatusCollected).
			Update("status", models.StatusConfirmed)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrInvalidStatus
		}
		if err := auditservice.Record(tx, auditservice.EventChecklistConfirm, userId, "checklist_item", itemId, models.StatusCollected, models.StatusConfirmed); err != nil {
			log.Errorf("操作审计写入失败 event=%s objectId=%d: %v", auditservice.EventChecklistConfirm, itemId, err)
		}
		return nil
	})
}

// MissingItems 返回项目里收集状态不是「已确认」的清单项（含未收集与已收集），
// 按 Sort（并列时按 Id）排序。置「待交付」前的缺失校验用它判断（见
// app/project/service/status.go 的 Transition）。
func MissingItems(db *gorm.DB, projectId int) ([]models.ChecklistItem, error) {
	var items []models.ChecklistItem
	err := db.Where("project_id = ? AND status <> ?", projectId, models.StatusConfirmed).
		Order("sort asc").Order("id asc").Find(&items).Error
	return items, err
}
