package dto

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	leaddto "tianjixing/client-ops/app/lead/service/dto"
	"tianjixing/client-ops/app/customer/models"
	"tianjixing/client-ops/common/dto"
)

type CustomerSearch struct {
	dto.Pagination `search:"-"`
	CompanyName    string `form:"companyName" search:"type:icontains;column:company_name;table:customer"`
	Industry       string `form:"industry" search:"type:exact;column:industry;table:customer"`
}

func (m *CustomerSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *CustomerSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// CustomerControl 客户新建与编辑请求。
type CustomerControl struct {
	CustomerId  int    `json:"customerId"`
	CompanyName string `json:"companyName"`
	Industry    string `json:"industry"`
	Remark      string `json:"remark"`
}

func (s *CustomerControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

func (s *CustomerControl) ToModel() (*models.Customer, error) {
	if strings.TrimSpace(s.CompanyName) == "" {
		return nil, errors.New("公司名必填")
	}
	return &models.Customer{
		CustomerId:  s.CustomerId,
		CompanyName: strings.TrimSpace(s.CompanyName),
		Industry:    s.Industry,
		Remark:      s.Remark,
	}, nil
}

type CustomerById struct {
	dto.ObjectById
}

type ContactSearch struct {
	dto.Pagination `search:"-"`
	CustomerId     int `form:"customerId" search:"type:exact;column:customer_id;table:customer_contact"`
}

func (m *ContactSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *ContactSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// ContactControl 联系人新建与编辑请求。手机号格式与线索一致，复用 lead 的校验。
type ContactControl struct {
	ContactId   int    `json:"contactId"`
	CustomerId  int    `json:"customerId"`
	ContactName string `json:"contactName"`
	Phone       string `json:"phone"`
}

func (s *ContactControl) Bind(ctx *gin.Context) error {
	if err := ctx.ShouldBind(s); err != nil {
		return err
	}
	return leaddto.ValidatePhone(s.Phone)
}

func (s *ContactControl) ToModel() (*models.CustomerContact, error) {
	if err := leaddto.ValidatePhone(s.Phone); err != nil {
		return nil, err
	}
	return &models.CustomerContact{
		ContactId:   s.ContactId,
		CustomerId:  s.CustomerId,
		ContactName: strings.TrimSpace(s.ContactName),
		Phone:       s.Phone,
	}, nil
}

type ContactById struct {
	dto.ObjectById
}

type TimelineSearch struct {
	dto.Pagination `search:"-"`
	CustomerId     int `form:"customerId" search:"type:exact;column:customer_id;table:customer_timeline"`
}

func (m *TimelineSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *TimelineSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// ConvertReq 线索转化请求。
type ConvertReq struct {
	LeadId int `json:"leadId"`
}

func (s *ConvertReq) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}
