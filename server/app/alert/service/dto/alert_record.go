package dto

import (
	"errors"

	"github.com/gin-gonic/gin"

	"tianjixing/client-ops/common/dto"
)

// RecordSearch 提醒记录列表查询（GET /api/v1/alert-record）：
// status/type 均为可选精确过滤，缺省时不过滤列出全部（前端按状态页签、
// 按事件类型筛选用）。
type RecordSearch struct {
	dto.Pagination `search:"-"`
	Status         string `form:"status" search:"type:exact;column:status;table:alert_record"`
	Type           string `form:"type" search:"type:exact;column:type;table:alert_record"`
}

func (m *RecordSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *RecordSearch) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(m)
}

// ClaimControl 认领请求（PUT /api/v1/alert-record/claim）body {"id"}。
type ClaimControl struct {
	Id int `json:"id"`
}

func (s *ClaimControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// Validate id 必为正整数。目标行的当前状态由 service 层事务内
// 先读后写守卫裁决，不在此处校验。
func (s *ClaimControl) Validate() error {
	if s.Id <= 0 {
		return errors.New("id 必填且须为正整数")
	}
	return nil
}
