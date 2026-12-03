package dto

import (
	"errors"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/app/lead/models"
	"tianjixing/client-ops/common/dto"
)

// phonePattern 中国大陆手机号：1 开头、11 位。
var phonePattern = regexp.MustCompile(`^1\d{10}$`)

// ErrInvalidPhone 手机号格式不合法。
var ErrInvalidPhone = errors.New("手机号格式不正确，应为 11 位大陆手机号")

// ValidatePhone 校验手机号格式，供新增、编辑、导入共用。
func ValidatePhone(phone string) error {
	if !phonePattern.MatchString(phone) {
		return ErrInvalidPhone
	}
	return nil
}

type LeadSearch struct {
	dto.Pagination `search:"-"`
	CompanyName    string `form:"companyName" search:"type:icontains;column:company_name;table:lead"`
	Phone          string `form:"phone" search:"type:exact;column:phone;table:lead"`
	Source         string `form:"source" search:"type:exact;column:source;table:lead"`
	Intention      string `form:"intention" search:"type:exact;column:intention;table:lead"`
	Status         string `form:"status" search:"type:exact;column:status;table:lead"`
}

func (m *LeadSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *LeadSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

type LeadControl struct {
	LeadId      int    `json:"leadId"`
	CompanyName string `json:"companyName" validate:"required"`
	Contact     string `json:"contact"`
	Phone       string `json:"phone" validate:"required"`
	Source      string `json:"source"`
	Intention   string `json:"intention"`
	Status      string `json:"status"`
}

func (s *LeadControl) Bind(ctx *gin.Context) error {
	if err := ctx.ShouldBind(s); err != nil {
		return err
	}
	return ValidatePhone(s.Phone)
}

func (s *LeadControl) ToModel() (*models.Lead, error) {
	if err := ValidatePhone(s.Phone); err != nil {
		return nil, err
	}
	return &models.Lead{
		LeadId:      s.LeadId,
		CompanyName: s.CompanyName,
		Contact:     s.Contact,
		Phone:       s.Phone,
		Source:      s.Source,
		Intention:   s.Intention,
		Status:      s.Status,
	}, nil
}

type LeadById struct {
	dto.ObjectById
}

type LeadFollowUpControl struct {
	LeadId  int    `json:"leadId" validate:"required"`
	Content string `json:"content" validate:"required"`
}

func (s *LeadFollowUpControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

func (s *LeadFollowUpControl) ToModel() (*models.LeadFollowUp, error) {
	return &models.LeadFollowUp{
		LeadId:  s.LeadId,
		Content: s.Content,
	}, nil
}
