package dto

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/project/models"
	"tianjixing/client-ops/common/dto"
)

// ErrFormsEmpty 最终形态至少选择一项。
var ErrFormsEmpty = errors.New("最终形态至少选择一项")

// ParseForms 解析形态多选的逗号串：去空白、去重，至少一项且均在值域内。
//
// 结果按清单的形态顺序输出（web,miniapp,cloud），保证同一组合只有一种存储形式。
func ParseForms(raw string) ([]string, error) {
	want := make(map[string]bool)
	for _, f := range strings.Split(raw, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !isKnownForm(f) {
			return nil, fmt.Errorf("形态「%s」不合法，可选 web、miniapp、cloud", f)
		}
		want[f] = true
	}
	var out []string
	for _, f := range checklistmodels.FormOrder {
		if want[f] {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil, ErrFormsEmpty
	}
	return out, nil
}

func isKnownForm(f string) bool {
	for _, k := range checklistmodels.FormOrder {
		if k == f {
			return true
		}
	}
	return false
}

type ProjectSearch struct {
	dto.Pagination `search:"-"`
	ProjectName    string `form:"projectName" search:"type:icontains;column:project_name;table:project"`
	Status         string `form:"status" search:"type:exact;column:status;table:project"`
	CustomerId     int    `form:"customerId" search:"type:exact;column:customer_id;table:project"`
}

func (m *ProjectSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *ProjectSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// ProjectControl 项目新建与编辑请求。Status 不在此，只能经状态流转接口修改。
type ProjectControl struct {
	ProjectId   int    `json:"projectId"`
	ProjectName string `json:"projectName"`
	CustomerId  int    `json:"customerId"`
	ContractId  int    `json:"contractId"`
	Forms       string `json:"forms"`
	Owner       int    `json:"owner"`
}

func (s *ProjectControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// ToModel 校验名称与形态并转为模型，形态存为规范化的逗号串。
func (s *ProjectControl) ToModel() (*models.Project, error) {
	if strings.TrimSpace(s.ProjectName) == "" {
		return nil, errors.New("项目名称必填")
	}
	forms, err := ParseForms(s.Forms)
	if err != nil {
		return nil, err
	}
	return &models.Project{
		ProjectId:   s.ProjectId,
		ProjectName: strings.TrimSpace(s.ProjectName),
		CustomerId:  s.CustomerId,
		ContractId:  s.ContractId,
		Forms:       strings.Join(forms, ","),
		Owner:       s.Owner,
	}, nil
}

type ProjectById struct {
	dto.ObjectById
}

// ProjectStatusControl 状态流转请求。
type ProjectStatusControl struct {
	ProjectId int    `json:"projectId"`
	Status    string `json:"status"`
}

func (s *ProjectStatusControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}
