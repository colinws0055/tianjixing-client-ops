package service

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/ticket/models"
	"tianjixing/client-ops/app/ticket/service/dto"
)

// ErrTicketNotFound 工单不存在（或已软删、无权操作）。
var ErrTicketNotFound = errors.New("工单不存在或无权操作")

// ErrIllegalTransition 工单状态不允许此流转。
var ErrIllegalTransition = errors.New("工单状态不允许此流转")

// ErrTicketClosed 已关闭工单不可继续评论。
var ErrTicketClosed = errors.New("工单已关闭，不可评论")

var statusOrder = []string{models.StatusPending, models.StatusProcessing, models.StatusClosed}

// CreateTicket 创建工单并固定初始状态为「待处理」；来源通道由调用方按入口指定。
//
// create_by 列的命名空间是内部用户 ID（actions.Permission 的数据权限
// 联表按它对 sys_user）：miniapp 通道的调用方传入的是客户联系人 ID，
// 与内部用户共用同一 int 列空间，原样落库会让客户联系人 ID 冒充内部
// 用户参与数据权限联表——因此 miniapp 通道归零，internal 通道保持传入
// 的内部用户 ID。
func CreateTicket(db *gorm.DB, ticket *models.Ticket, createBy int) error {
	ticket.Status = models.StatusPending
	if ticket.Channel == models.ChannelMiniapp {
		createBy = 0
	}
	ticket.SetCreateBy(createBy)
	ticket.SetUpdateBy(createBy)
	return db.Create(ticket).Error
}

// ListTickets 按给定归属范围查询工单，空结果返回空切片而非 nil。
func ListTickets(db *gorm.DB, scope func(*gorm.DB) *gorm.DB) ([]models.Ticket, error) {
	list := make([]models.Ticket, 0)
	err := db.Scopes(scope).Order("id asc").Find(&list).Error
	return list, err
}

// GetTicket 查询详情及时间线；评论按创建时间升序，同刻按 Id 升序兜底。
func GetTicket(db *gorm.DB, ticketId int, scope func(*gorm.DB) *gorm.DB) (*dto.TicketDetail, error) {
	detail := &dto.TicketDetail{Comments: make([]models.TicketComment, 0)}
	if err := db.Scopes(scope).Where("id = ?", ticketId).First(&detail.Ticket).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTicketNotFound
		}
		return nil, err
	}
	if err := db.Where("ticket_id = ?", ticketId).Order("created_at asc").Order("id asc").Find(&detail.Comments).Error; err != nil {
		return nil, err
	}
	return detail, nil
}

// AddComment 在归属范围内追加评论。先查工单再判关闭，避免越权请求泄露状态。
func AddComment(db *gorm.DB, ticketId int, comment *models.TicketComment, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var ticket models.Ticket
		if err := tx.Scopes(scope).Where("id = ?", ticketId).First(&ticket).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTicketNotFound
			}
			return err
		}
		if ticket.Status == models.StatusClosed {
			return ErrTicketClosed
		}
		comment.TicketId = ticketId
		comment.SetCreateBy(comment.AuthorId)
		comment.SetUpdateBy(comment.AuthorId)
		return tx.Create(comment).Error
	})
}

// CanTransit 判断工单状态能否从 from 流转到 to：只允许相邻前进。
func CanTransit(from, to string) bool {
	for i, status := range statusOrder {
		if status == from {
			return i+1 < len(statusOrder) && statusOrder[i+1] == to
		}
	}
	return false
}

// Transition 在事务内读取当前状态，校验后以原状态为守卫更新。
func Transition(db *gorm.DB, ticketId int, to string, updateBy int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var ticket models.Ticket
		if err := tx.Scopes(scope).Where("id = ?", ticketId).First(&ticket).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTicketNotFound
			}
			return err
		}
		if !CanTransit(ticket.Status, to) {
			return fmt.Errorf("%w：%s → %s", ErrIllegalTransition, ticket.Status, to)
		}
		res := tx.Model(&models.Ticket{}).Scopes(scope).
			Where("id = ? AND status = ?", ticketId, ticket.Status).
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

// Assign 在数据权限范围内指派内部用户；assignee=0 表示取消指派。
func Assign(db *gorm.DB, ticketId, assignee, updateBy int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var ticket models.Ticket
		if err := tx.Scopes(scope).Where("id = ?", ticketId).First(&ticket).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTicketNotFound
			}
			return err
		}
		res := tx.Model(&models.Ticket{}).Scopes(scope).Where("id = ?", ticketId).
			Updates(map[string]any{"assignee": assignee, "update_by": updateBy})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrTicketNotFound
		}
		return nil
	})
}
