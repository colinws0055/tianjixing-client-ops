package dto

import (
	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/common/dto"
)

// TemplateSearch 模板项列表查询，支持按形态（web/miniapp/cloud）精确过滤。
type TemplateSearch struct {
	dto.Pagination `search:"-"`
	Form           string `form:"form" search:"type:exact;column:form;table:checklist_template_item"`
}

func (m *TemplateSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *TemplateSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// TemplateControl 模板项新增与编辑。
type TemplateControl struct {
	Id       int    `json:"id"`
	Form     string `json:"form" validate:"required"`     // 形态：web/miniapp/cloud
	ItemName string `json:"itemName" validate:"required"` // 项名
	Sort     int    `json:"sort"`                         // 排序
}

func (s *TemplateControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

func (s *TemplateControl) ToModel() (*models.ChecklistTemplateItem, error) {
	return &models.ChecklistTemplateItem{
		Id:       s.Id,
		Form:     s.Form,
		ItemName: s.ItemName,
		Sort:     s.Sort,
	}, nil
}

// TemplateById 按 id 查详情/删除，继承 dto.ObjectById 的 Bind 与 GetId。
type TemplateById struct {
	dto.ObjectById
}
