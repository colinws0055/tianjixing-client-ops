package dto

import (
	"github.com/gin-gonic/gin"

	"tianjixing/client-ops/common/dto"
)

// LogSearch 审计列表查询：event/objectId/userId 可选精确过滤，缺省列出全部。
type LogSearch struct {
	dto.Pagination `search:"-"`
	Event          string `form:"event" search:"type:exact;column:event;table:audit_log"`
	ObjectId       int    `form:"objectId" search:"type:exact;column:object_id;table:audit_log"`
	UserId         int    `form:"userId" search:"type:exact;column:user_id;table:audit_log"`
}

func (m *LogSearch) GetNeedSearch() interface{} { return *m }

func (m *LogSearch) Bind(ctx *gin.Context) error { return ctx.ShouldBind(m) }
