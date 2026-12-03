package dto

import (
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/app/contract/models"
	"tianjixing/client-ops/common/dto"
)

// dateLayout 日期入参格式，与前端 Element Plus date-picker 默认输出一致。
const dateLayout = "2006-01-02"

var (
	// ErrServiceRange 服务止日期早于服务起日期。
	ErrServiceRange = errors.New("服务止日期必须不早于服务起日期")
	// ErrNegativeAmount 合同金额或年服务费为负。
	ErrNegativeAmount = errors.New("金额与年服务费不可为负数")
	// ErrCustomerRequired 未指定客户。
	ErrCustomerRequired = errors.New("客户必填")
)

// parseDate 解析 YYYY-MM-DD 日期，空串视为未填（返回 nil）。
func parseDate(name string, s *string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation(dateLayout, strings.TrimSpace(*s), time.Local)
	if err != nil {
		return nil, errors.New(name + "格式应为 YYYY-MM-DD")
	}
	return &t, nil
}

type ContractSearch struct {
	dto.Pagination `search:"-"`
	CustomerId     int `form:"customerId" search:"type:exact;column:customer_id;table:contract"`
}

func (m *ContractSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *ContractSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// ContractControl 合同新建与编辑请求。日期以 YYYY-MM-DD 字符串入参，在 ToModel 中解析并校验。
type ContractControl struct {
	ContractId   int     `json:"contractId"`
	ContractName string  `json:"contractName"`
	CustomerId   int     `json:"customerId"`
	Amount       float64 `json:"amount"`
	SignDate     *string `json:"signDate"`
	ServiceStart *string `json:"serviceStart"`
	ServiceEnd   *string `json:"serviceEnd"`
	AnnualFee    float64 `json:"annualFee"`
	AnnualFeeDue *string `json:"annualFeeDue"`
}

func (s *ContractControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// ToModel 解析日期并校验，校验规则见 ValidateContract。
//
// 年费到期日推导：AnnualFeeDue 为空、年服务费大于 0 且服务止日期非空时，取服务止日期作为年费到期日。
// 这是入库前的默认值，前端可改；R3 提醒扫描直接读取入库的 annual_fee_due。
func (s *ContractControl) ToModel() (*models.Contract, error) {
	signDate, err := parseDate("签订日", s.SignDate)
	if err != nil {
		return nil, err
	}
	start, err := parseDate("服务起日期", s.ServiceStart)
	if err != nil {
		return nil, err
	}
	end, err := parseDate("服务止日期", s.ServiceEnd)
	if err != nil {
		return nil, err
	}
	due, err := parseDate("年费到期日", s.AnnualFeeDue)
	if err != nil {
		return nil, err
	}
	if due == nil && s.AnnualFee > 0 && end != nil {
		due = end
	}
	m := &models.Contract{
		ContractId:   s.ContractId,
		ContractName: strings.TrimSpace(s.ContractName),
		CustomerId:   s.CustomerId,
		Amount:       s.Amount,
		SignDate:     signDate,
		ServiceStart: start,
		ServiceEnd:   end,
		AnnualFee:    s.AnnualFee,
		AnnualFeeDue: due,
	}
	if err := ValidateContract(m); err != nil {
		return nil, err
	}
	return m, nil
}

// ValidateContract 校验合同的业务规则：挂靠客户必填、金额与年费非负、服务止不早于服务起。
// ToModel 与服务层的新增、编辑入口共用，保证任何入库路径都经过同一份校验。
func ValidateContract(m *models.Contract) error {
	if m.CustomerId <= 0 {
		return ErrCustomerRequired
	}
	if m.Amount < 0 || m.AnnualFee < 0 {
		return ErrNegativeAmount
	}
	if m.ServiceStart != nil && m.ServiceEnd != nil && m.ServiceEnd.Before(*m.ServiceStart) {
		return ErrServiceRange
	}
	return nil
}

type ContractById struct {
	dto.ObjectById
}
