package service

import (
	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
)

// ListFollowUps 按创建时间升序返回某线索的跟进记录。
//
// 先按 scope 在 lead 表上确认线索可见，不可见（越界或不存在）时返回空列表，不泄露跟进内容；
// 可见后再查 lead_follow_up。两步查询而非 JOIN：跟进表本身无 create_by 权限字段，口径只取决于线索。
func ListFollowUps(db *gorm.DB, leadId int, scope func(*gorm.DB) *gorm.DB) ([]models.LeadFollowUp, error) {
	var visible int64
	lq := db.Model(&models.Lead{}).Where("lead_id = ?", leadId)
	if scope != nil {
		lq = lq.Scopes(scope)
	}
	if err := lq.Count(&visible).Error; err != nil {
		return nil, err
	}
	out := make([]models.LeadFollowUp, 0)
	if visible == 0 {
		return out, nil
	}
	if err := db.Model(&models.LeadFollowUp{}).
		Where("lead_id = ?", leadId).
		Order("created_at ASC, follow_up_id ASC").
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}
