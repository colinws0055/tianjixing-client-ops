package service

import (
	"encoding/json"
	"errors"
	"fmt"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/audit/models"
	"tianjixing/client-ops/app/audit/service/dto"
	cdto "tianjixing/client-ops/common/dto"
	"tianjixing/client-ops/common/middleware/handler"
)

// F20 审计事件名，埋点与列表过滤统一使用这些常量。
const (
	EventAkCreate         = "ak_create"
	EventAkUpdate         = "ak_update"
	EventAkDelete         = "ak_delete"
	EventPriceSet         = "price_set"
	EventChecklistConfirm = "checklist_confirm"
	EventLogin            = "login"
)

func init() {
	// common 不反向依赖 app：由审计模块向内部登录成功路径注册后置钩子。
	handler.LoginSuccessHook = recordLogin
}

// Record 序列化前值/后值并写入审计表。nil 由 encoding/json 记为字面量 null。
// 错误返回给埋点调用方；调用方只记日志、不阻断业务（审计可用性低于业务）。
func Record(db *gorm.DB, event string, userId int, objectType string, objectId int, oldVal, newVal any) error {
	oldJSON, err := json.Marshal(oldVal)
	if err != nil {
		return fmt.Errorf("序列化审计前值: %w", err)
	}
	newJSON, err := json.Marshal(newVal)
	if err != nil {
		return fmt.Errorf("序列化审计后值: %w", err)
	}
	row := models.AuditLog{
		UserId:     userId,
		Event:      event,
		ObjectType: objectType,
		ObjectId:   objectId,
		OldValue:   string(oldJSON),
		NewValue:   string(newJSON),
	}
	if err := db.Create(&row).Error; err != nil {
		return fmt.Errorf("写入操作审计: %w", err)
	}
	return nil
}

// List 按 search tag 组合过滤与分页；count 为过滤后的总行数。
func List(db *gorm.DB, req *dto.LogSearch) ([]models.AuditLog, int64, error) {
	rows := make([]models.AuditLog, 0)
	var count int64
	err := db.Model(&models.AuditLog{}).Scopes(
		cdto.MakeCondition(req.GetNeedSearch()),
		cdto.Paginate(req.GetPageSize(), req.GetPageIndex()),
	).Find(&rows).Limit(-1).Offset(-1).Count(&count).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, err
	}
	return rows, count, nil
}

// recordLogin 内部登录成功审计：对象即用户本人，登录没有业务前值/后值。
func recordLogin(db *gorm.DB, userId int) {
	if err := Record(db, EventLogin, userId, "user", userId, nil, nil); err != nil {
		log.Errorf("操作审计写入失败 event=%s userId=%d: %v", EventLogin, userId, err)
	}
}
