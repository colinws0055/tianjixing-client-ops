package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/audit/service"
	"tianjixing/client-ops/app/audit/service/dto"
)

// Index 操作审计列表（F20）。
//
//	GET /api/v1/audit-log?event=&objectId=&userId=&pageIndex=&pageSize=
//
// 权限标识 audit:log:list；只读，不提供删除或导出。
// @Summary 操作审计列表
// @Tags 操作审计
// @Param event query string false "事件"
// @Param objectId query int false "对象ID"
// @Param userId query int false "操作人ID"
// @Param pageIndex query int false "页码"
// @Param pageSize query int false "页条数"
// @Success 200 {object} response.Response
// @Router /api/v1/audit-log [get]
// @Security Bearer
func Index(c *gin.Context) {
	var req dto.LogSearch
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	list, count, err := service.List(db.WithContext(c.Request.Context()), &req)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	response.PageOK(c, list, int(count), req.GetPageIndex(), req.GetPageSize(), "查询成功")
}
