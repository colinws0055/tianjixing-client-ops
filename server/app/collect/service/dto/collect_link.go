package dto

import (
	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/common/dto"
)

// CollectLinkSearch 收集链接列表查询（GET /api/v1/collect-link），
// 只读，projectId 精确过滤。
type CollectLinkSearch struct {
	dto.Pagination `search:"-"`
	ProjectId      int `form:"projectId" search:"type:exact;column:project_id;table:collect_link"`
}

func (m *CollectLinkSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *CollectLinkSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// CollectLinkCreate 创建链接请求（POST /api/v1/collect-link）。
// days 缺省（0）按 14 天计，取值范围 1–90 由 handler 校验；
// 凭码一律服务端生成，不接受请求指定。
type CollectLinkCreate struct {
	ProjectId int `json:"projectId" binding:"required"`
	Days      int `json:"days"`
}

// CollectLinkRevoke 撤销链接请求（PUT /api/v1/collect-link/revoke）。
type CollectLinkRevoke struct {
	Id int `json:"id"`
}

func (s *CollectLinkRevoke) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}
