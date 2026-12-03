package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/customer/models"
	leadmodels "tianjixing/client-ops/app/lead/models"
	leadservice "tianjixing/client-ops/app/lead/service"
)

// 转化事件写入时间线的描述。
const eventConvertedFromLead = "由线索转化生成客户"

// 手机号唯一索引名，与迁移 1786700017000 中的定义一致。
const phoneUniqueIndex = "uk_customer_contact_phone"

var (
	// ErrLeadNotFound 线索不存在（或已软删、无权操作）。
	ErrLeadNotFound = errors.New("线索不存在或无权操作")
	// ErrLeadAlreadyConverted 线索已转化，不可重复转化。
	ErrLeadAlreadyConverted = errors.New("该线索已转化，不可重复转化")
	// ErrLeadMerged 线索已并入其他线索，不可转化。
	ErrLeadMerged = errors.New("该线索已合并到其他线索，不可转化")
	// ErrPhoneTaken 手机号已被其他联系人占用（软删除的记录不计）。
	ErrPhoneTaken = errors.New("该手机号已存在于其他联系人，不可重复录入")
	// ErrCustomerNotFound 客户不存在或无权操作。
	ErrCustomerNotFound = errors.New("客户不存在或无权操作")
	// ErrContactNotFound 联系人不存在或无权操作。
	ErrContactNotFound = errors.New("联系人不存在或无权操作")
)

// ConvertLead 线索转化：在同一事务内生成客户、联系人与时间线，并将线索置为「已转化」。
//
// scope 为线索的数据权限过滤，与 R1-1 线索列表口径一致：数据范围外的线索视同不存在。
// 任一步失败整个事务回滚，线索状态与客户数据保持一致。手机号冲突由 checkPhoneFree 在事务内前置校验，
// 并发下若仍冲突则由唯一索引拒绝，同样映射为 ErrPhoneTaken 并整体回滚。
//
// 本函数内部以 db.Transaction 开启事务；若调用方已处于外层事务，gorm v2 会以 SavePoint 嵌套，
// 内层的业务错误只回滚到保存点，外层可继续。
func ConvertLead(db *gorm.DB, leadId int, operatorId int, scope func(*gorm.DB) *gorm.DB) (customerId int, err error) {
	err = db.Transaction(func(tx *gorm.DB) error {
		var lead leadmodels.Lead
		if err := tx.Scopes(scope).Where("lead_id = ? AND deleted_at = 0", leadId).First(&lead).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrLeadNotFound
			}
			return err
		}
		switch lead.Status {
		case leadservice.LeadStatusConverted:
			return ErrLeadAlreadyConverted
		case leadservice.LeadStatusMerged:
			return ErrLeadMerged
		}

		if err := checkPhoneFree(tx, lead.Phone, 0); err != nil {
			return err
		}

		customer := models.Customer{
			CompanyName: lead.CompanyName,
			FromLeadId:  leadId,
		}
		customer.SetCreateBy(operatorId)
		if err := tx.Create(&customer).Error; err != nil {
			return err
		}

		contact := models.CustomerContact{
			CustomerId:  customer.CustomerId,
			ContactName: lead.Contact,
			Phone:       lead.Phone,
		}
		contact.SetCreateBy(operatorId)
		if err := tx.Create(&contact).Error; err != nil {
			return mapPhoneDuplicate(err)
		}

		timeline := models.CustomerTimeline{
			CustomerId: customer.CustomerId,
			Event:      eventConvertedFromLead,
		}
		timeline.SetCreateBy(operatorId)
		if err := tx.Create(&timeline).Error; err != nil {
			return err
		}

		res := tx.Model(&leadmodels.Lead{}).Scopes(scope).
			Where("lead_id = ? AND status = ?", leadId, lead.Status).
			Updates(map[string]any{"status": leadservice.LeadStatusConverted, "update_by": operatorId})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrLeadAlreadyConverted
		}

		customerId = customer.CustomerId
		return nil
	})
	if err != nil {
		return 0, err
	}
	return customerId, nil
}

// checkPhoneFree 校验手机号在全库（含所有客户）未被占用。excludeContactId 为本身的联系人编号，编辑时排除自己。
//
// 运行时模型用的是毫秒标记而非 gorm.DeletedAt，gorm 不会自动排除软删行，因此这里显式 deleted_at = 0，
// 已删联系人的号码可以重新使用，与唯一索引含 deleted_at 的语义一致。
func checkPhoneFree(tx *gorm.DB, phone string, excludeContactId int) error {
	var n int64
	q := tx.Model(&models.CustomerContact{}).Where("phone = ? AND deleted_at = 0", phone)
	if excludeContactId > 0 {
		q = q.Where("contact_id <> ?", excludeContactId)
	}
	if err := q.Count(&n).Error; err != nil {
		return fmt.Errorf("校验手机号失败: %w", err)
	}
	if n > 0 {
		return ErrPhoneTaken
	}
	return nil
}

// requireCustomerVisible 确认客户存在且在调用方的数据范围内，否则返回 ErrCustomerNotFound。
func requireCustomerVisible(tx *gorm.DB, customerId int, scope func(*gorm.DB) *gorm.DB) error {
	if customerId <= 0 {
		return ErrCustomerNotFound
	}
	var n int64
	if err := tx.Model(&models.Customer{}).Scopes(scope).
		Where("customer_id = ? AND deleted_at = 0", customerId).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrCustomerNotFound
	}
	return nil
}

// CreateContact 新增联系人，手机号全库唯一。scope 为客户的数据权限过滤：挂到范围外的客户下视同客户不存在。
func CreateContact(db *gorm.DB, c *models.CustomerContact, operatorId int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := requireCustomerVisible(tx, c.CustomerId, scope); err != nil {
			return err
		}
		if err := checkPhoneFree(tx, c.Phone, 0); err != nil {
			return err
		}
		c.SetCreateBy(operatorId)
		return mapPhoneDuplicate(tx.Create(c).Error)
	})
}

// UpdateContact 编辑联系人，手机号全库唯一（排除自身）。scope 为联系人的数据权限过滤，
// 改挂的目标客户同样须在调用方范围内，与 CreateContact 一致。
func UpdateContact(db *gorm.DB, c *models.CustomerContact, operatorId int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var old models.CustomerContact
		if err := tx.Scopes(scope).Where("contact_id = ? AND deleted_at = 0", c.ContactId).First(&old).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrContactNotFound
			}
			return err
		}
		if err := requireCustomerVisible(tx, c.CustomerId, scope); err != nil {
			return err
		}
		if err := checkPhoneFree(tx, c.Phone, c.ContactId); err != nil {
			return err
		}
		return mapPhoneDuplicate(tx.Model(&models.CustomerContact{}).Scopes(scope).
			Where("contact_id = ? AND deleted_at = 0", c.ContactId).
			Updates(map[string]any{
				"customer_id":  c.CustomerId,
				"contact_name": c.ContactName,
				"phone":        c.Phone,
				"update_by":    operatorId,
			}).Error)
	})
}

// mapPhoneDuplicate 把手机号唯一索引的冲突错误转为 ErrPhoneTaken。
//
// 前置校验 checkPhoneFree 与插入之间存在竞争窗口，并发下另一事务可能先写入同号，
// 此时唯一索引拒绝写入。这属于业务冲突而非服务器故障，须与前置校验返回同一错误。
// 生产走 MySQL，按 *mysql.MySQLError 编号 1062 加索引名做结构化判断；
// sqlite 仅供本包测试，其唯一约束报错不在此识别、原样上抛（见 convert_test.go）。
func mapPhoneDuplicate(err error) error {
	if err == nil {
		return nil
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 && strings.Contains(me.Message, phoneUniqueIndex) {
		return ErrPhoneTaken
	}
	return err
}
