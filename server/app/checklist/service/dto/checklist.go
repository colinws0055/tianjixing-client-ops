package dto

import (
	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/common/dto"
)

// ChecklistItemSearch 按项目查询交付清单项，只读。projectId 必填，由路由层 apis.RequireProjectId 保证。
type ChecklistItemSearch struct {
	dto.Pagination `search:"-"`
	ProjectId      int `form:"projectId" search:"type:exact;column:project_id;table:checklist_item"`
}

func (m *ChecklistItemSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *ChecklistItemSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}
