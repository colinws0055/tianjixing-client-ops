package service

import (
	"errors"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/contract/models"
	dto "tianjixing/client-ops/app/contract/service/dto"
	customermodels "tianjixing/client-ops/app/customer/models"
)

var (
	// ErrContractNotFound 合同不存在或无权操作（范围外视同不存在）。
	ErrContractNotFound = errors.New("合同不存在或无权操作")
	// ErrCustomerNotFound 客户不存在或无权操作。
	ErrCustomerNotFound = errors.New("客户不存在或无权操作")
)

// customerVisible 返回调用方数据范围内未软删客户的 customer_id 子查询。
//
// 合同挂靠客户，其可见性跟随客户的数据范围：范围外的客户及其合同对调用方视同不存在。
// scope 为 customer 表的数据权限过滤，与客户模块口径一致。
func customerVisible(db *gorm.DB, scope func(*gorm.DB) *gorm.DB) *gorm.DB {
	s := db.Session(&gorm.Session{NewDB: true})
	return s.Model(&customermodels.Customer{}).Scopes(scope).
		Where("deleted_at = 0").Select("customer_id")
}

// requireCustomerVisible 确认客户存在且在调用方的数据范围内，否则返回 ErrCustomerNotFound。
func requireCustomerVisible(tx *gorm.DB, customerId int, scope func(*gorm.DB) *gorm.DB) error {
	if customerId <= 0 {
		return ErrCustomerNotFound
	}
	var n int64
	if err := tx.Model(&customermodels.Customer{}).Scopes(scope).
		Where("customer_id = ? AND deleted_at = 0", customerId).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrCustomerNotFound
	}
	return nil
}

// ListContracts 分页查询合同，仅返回挂靠于调用方可见客户的合同。
func ListContracts(db *gorm.DB, scope func(*gorm.DB) *gorm.DB, conds []func(*gorm.DB) *gorm.DB, paginate func(*gorm.DB) *gorm.DB) ([]models.Contract, int64, error) {
	list := make([]models.Contract, 0)
	var count int64
	base := func() *gorm.DB {
		return db.Session(&gorm.Session{NewDB: true}).Model(&models.Contract{}).Scopes(conds...).
			Where("contract.customer_id IN (?)", customerVisible(db, scope))
	}
	if err := base().Count(&count).Error; err != nil {
		return nil, 0, err
	}
	if err := base().Scopes(paginate).Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, count, nil
}

// GetContract 查询单条合同，合同或其客户在调用方范围外时返回 ErrContractNotFound。
func GetContract(db *gorm.DB, id int, scope func(*gorm.DB) *gorm.DB) (*models.Contract, error) {
	var c models.Contract
	err := db.Model(&models.Contract{}).
		Where("contract_id = ? AND deleted_at = 0 AND customer_id IN (?)", id, customerVisible(db, scope)).
		First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrContractNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateContract 新增合同，挂靠的客户须在调用方范围内。主键由数据库分配，忽略客户端传入的 ContractId。
func CreateContract(db *gorm.DB, c *models.Contract, operatorId int, scope func(*gorm.DB) *gorm.DB) error {
	if err := dto.ValidateContract(c); err != nil {
		return err
	}
	c.ContractId = 0
	return db.Transaction(func(tx *gorm.DB) error {
		if err := requireCustomerVisible(tx, c.CustomerId, scope); err != nil {
			return err
		}
		c.SetCreateBy(operatorId)
		return tx.Create(c).Error
	})
}

// DeleteContract 删除合同：合同及其挂靠的客户都须在调用方范围内，否则返回 ErrContractNotFound。
//
// 通用删除只按合同自身的 create_by 过滤，客户移出范围后创建人仍可删除，故此处先做客户可见性校验。
func DeleteContract(db *gorm.DB, id int, operatorId int, scope func(*gorm.DB) *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if _, err := GetContract(tx, id, scope); err != nil {
			return err
		}
		if err := tx.Model(&models.Contract{}).
			Where("contract_id = ? AND deleted_at = 0", id).
			Update("update_by", operatorId).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Contract{}, id).Error
	})
}

// UpdateContract 编辑合同：原合同与改挂的目标客户都须在调用方范围内。
func UpdateContract(db *gorm.DB, c *models.Contract, operatorId int, scope func(*gorm.DB) *gorm.DB) error {
	if err := dto.ValidateContract(c); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if _, err := GetContract(tx, c.ContractId, scope); err != nil {
			return err
		}
		if err := requireCustomerVisible(tx, c.CustomerId, scope); err != nil {
			return err
		}
		c.SetUpdateBy(operatorId)
		return tx.Model(&models.Contract{}).
			Where("contract_id = ? AND deleted_at = 0", c.ContractId).
			Updates(map[string]any{
				"contract_name":  c.ContractName,
				"customer_id":    c.CustomerId,
				"amount":         c.Amount,
				"sign_date":      c.SignDate,
				"service_start":  c.ServiceStart,
				"service_end":    c.ServiceEnd,
				"annual_fee":     c.AnnualFee,
				"annual_fee_due": c.AnnualFeeDue,
				"update_by":      operatorId,
			}).Error
	})
}
