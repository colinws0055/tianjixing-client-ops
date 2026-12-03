package service

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	checklistsvc "tianjixing/client-ops/app/checklist/service"
	"tianjixing/client-ops/app/project/models"
)

// ErrProjectNotFound 项目不存在（或已软删、无权操作）。
var ErrProjectNotFound = errors.New("项目不存在或无权操作")

// ErrIllegalTransition 状态流转不合法。
var ErrIllegalTransition = errors.New("项目状态不允许此流转")

// ErrChecklistIncomplete 清单未全部确认，不能置为「待交付」（F9）。
// 错误信息含缺失项名列表，errors.Is 可判别。
var ErrChecklistIncomplete = errors.New("清单未全部确认，不能置为待交付")

// statusOrder 是项目状态的唯一前进顺序。
var statusOrder = []string{
	models.StatusInProgress,
	models.StatusPendingDelivery,
	models.StatusDelivered,
	models.StatusMaintenance,
}

// CanTransit 判断状态能否从 from 流转到 to：只允许相邻前进。
//
// 不允许回退、不允许跳跃；自反（状态未变）也不算流转；未知状态一律拒绝。
func CanTransit(from, to string) bool {
	for i, s := range statusOrder {
		if s == from {
			return i+1 < len(statusOrder) && statusOrder[i+1] == to
		}
	}
	return false
}

// Transition 在事务内读取当前状态，校验通过后更新为 to。
//
// scope 为数据权限过滤，查询与更新都套用，与 UpdateProject 一致：数据范围外的项目视同不存在。
// 条件更新带上原状态作为守卫，并发下若状态已被他人改动则返回 ErrIllegalTransition。
//
// 置「待交付」（F9）时在 CanTransit 通过之后、落库之前做清单缺失校验：项目尚有
// 未确认（未收集或已收集）的清单项则返回 ErrChecklistIncomplete（信息含缺失项名），
// 同一事务内不落库；流向其他状态不校验。
func Transition(db *gorm.DB, projectId int, to string, updateBy int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var p models.Project
		if err := tx.Scopes(scope).Where("project_id = ?", projectId).First(&p).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrProjectNotFound
			}
			return err
		}
		if !CanTransit(p.Status, to) {
			return fmt.Errorf("%w：%s → %s", ErrIllegalTransition, p.Status, to)
		}
		if to == models.StatusPendingDelivery {
			missing, err := checklistsvc.MissingItems(tx, projectId)
			if err != nil {
				return err
			}
			if len(missing) > 0 {
				names := make([]string, 0, len(missing))
				for i := range missing {
					names = append(names, missing[i].ItemName)
				}
				return fmt.Errorf("%w：尚有 %d 项未确认：%s", ErrChecklistIncomplete, len(missing), strings.Join(names, "、"))
			}
		}
		res := tx.Model(&models.Project{}).Scopes(scope).
			Where("project_id = ? AND status = ?", projectId, p.Status).
			Updates(map[string]any{"status": to, "update_by": updateBy})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrIllegalTransition
		}
		return nil
	})
}
