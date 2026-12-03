package models

import (
	"time"

	"tianjixing/client-ops/common/models"
)

// Contract 客户合同。金额与年服务费均为 decimal(12,2)。
//
// AnnualFeeDue 是年费到期日，入库存储，供 R3 提醒扫描查询；
// 可由用户直接填写，为空且有年费与服务止日期时由 DTO 层取服务止日期推导。
type Contract struct {
	ContractId   int        `json:"contractId" gorm:"primaryKey;autoIncrement;comment:编码"`
	ContractName string     `json:"contractName" gorm:"size:255;comment:合同名称"`
	CustomerId   int        `json:"customerId" gorm:"index;comment:客户ID"`
	Amount       float64    `json:"amount" gorm:"type:decimal(12,2);comment:合同金额"`
	SignDate     *time.Time `json:"signDate" gorm:"comment:签订日"`
	ServiceStart *time.Time `json:"serviceStart" gorm:"comment:服务起"`
	ServiceEnd   *time.Time `json:"serviceEnd" gorm:"comment:服务止"`
	AnnualFee    float64    `json:"annualFee" gorm:"type:decimal(12,2);comment:年服务费"`
	AnnualFeeDue *time.Time `json:"annualFeeDue" gorm:"index;comment:年费到期日"`
	models.ControlBy
	models.ModelTime
}

func (*Contract) TableName() string {
	return "contract"
}

func (e *Contract) GetId() interface{} {
	return e.ContractId
}

func (e *Contract) SetCreateBy(createBy int) {
	e.CreateBy = createBy
}

func (e *Contract) SetUpdateBy(updateBy int) {
	e.UpdateBy = updateBy
}
