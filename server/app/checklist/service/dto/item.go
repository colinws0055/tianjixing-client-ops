package dto

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"tianjixing/client-ops/app/checklist/models"
)

// ItemControl 手工补项请求（POST /api/v1/checklist-item）。
// Status 不接受请求指定：补项初始固定「未收集」。
type ItemControl struct {
	ProjectId int    `json:"projectId"`
	ItemName  string `json:"itemName"`
	Form      string `json:"form"`
	Sort      int    `json:"sort"`
}

func (s *ItemControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// ToModel 校验并转为清单项模型。
func (s *ItemControl) ToModel() (*models.ChecklistItem, error) {
	if s.ProjectId <= 0 {
		return nil, errors.New("projectId 必填且须为正整数")
	}
	if strings.TrimSpace(s.ItemName) == "" {
		return nil, errors.New("项名必填")
	}
	if !isKnownForm(s.Form) {
		return nil, errors.New("形态不合法，可选 web、miniapp、cloud")
	}
	return &models.ChecklistItem{
		ProjectId: s.ProjectId,
		ItemName:  strings.TrimSpace(s.ItemName),
		Form:      s.Form,
		Sort:      s.Sort,
	}, nil
}

// ItemEditControl 编辑清单项请求（PUT /api/v1/checklist-item）：
// 仅项名与排序可改，status 一律走确认接口。
type ItemEditControl struct {
	Id       int    `json:"id"`
	ItemName string `json:"itemName"`
	Sort     int    `json:"sort"`
}

func (s *ItemEditControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// ToModel 校验并转为仅含可编辑字段的清单项模型。
func (s *ItemEditControl) ToModel() (*models.ChecklistItem, error) {
	if s.Id <= 0 {
		return nil, errors.New("id 必填且须为正整数")
	}
	if strings.TrimSpace(s.ItemName) == "" {
		return nil, errors.New("项名必填")
	}
	return &models.ChecklistItem{
		Id:       s.Id,
		ItemName: strings.TrimSpace(s.ItemName),
		Sort:     s.Sort,
	}, nil
}

// ItemById 按项 id 定位的请求（确认与删除共用）。
type ItemById struct {
	Id int `json:"id"`
}

func (s *ItemById) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// isKnownForm 校验形态取值域（web/miniapp/cloud），与模板项一致。
func isKnownForm(f string) bool {
	for _, k := range models.FormOrder {
		if k == f {
			return true
		}
	}
	return false
}
