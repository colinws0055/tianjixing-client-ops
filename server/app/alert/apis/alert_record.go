// 提醒记录 handler（PRD F18 静默与认领，R3-3）：列表 + 认领。
package apis

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/alert/models"
	"tianjixing/client-ops/app/alert/service"
	dto "tianjixing/client-ops/app/alert/service/dto"
	"tianjixing/client-ops/common/actions"
)

// ClaimAlertRecord 认领提醒记录（F18）：置 status=claimed、claimedBy=
// 当前用户、claimedAt=now，认领后扫描器对同对象同类型保持静默。
//
//	PUT /api/v1/alert-record/claim body {"id"}
//
// 仅 pending/sent 可认领（claimed/muted 拒绝，422）；不存在/数据范围外
// 统一 404。权限标识 alert:record:claim。
func ClaimAlertRecord(c *gin.Context) {
	var req dto.ClaimControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	if err := req.Validate(); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.AlertRecord{}).TableName(), actions.GetPermissionFromContext(c))
	err = service.ClaimRecord(db.WithContext(c.Request.Context()), req.Id, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrRecordNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrInvalidClaim):
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "认领失败")
	default:
		response.OK(c, req.Id, "认领成功")
	}
}
