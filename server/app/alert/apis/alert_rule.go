// 提醒规则更新 handler（I3）：通用 Update 走 Updates(object)，零值字段
//（空串 webhook）不进 SET，导致「清空 webhook」静默失效。此 handler 显式
// 列出可更新字段，空串一样落库；type 是唯一索引键、四类规则为固定集合，
// 更新入口一律忽略请求中的 type。
package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/alert/models"
	dto "tianjixing/client-ops/app/alert/service/dto"
	"tianjixing/client-ops/common/actions"
	commonmodels "tianjixing/client-ops/common/models"
)

// UpdateAlertRule 显式更新提醒规则的可变字段。
//
//	PUT /api/v1/alert-rule body {id, days, usageThreshold, webhook, status}
//
// Select 固定为 days/usage_threshold/webhook/status/update_by 五列：webhook
// 传空串即清空（下次扫描只落 pending 不推送）；update_by 随结构体值一次
// 写入（R4-0 收敛，不再末尾二次补写）；请求携带 type 一律忽略，
// 事件类型不可改（type 唯一索引 + 四类固定集合语义，见 models 注释）。
// 校验复用 dto.RuleControl 的 ToModel 规则（档位/阈值/webhook 格式）。
// 权限标识 alert:rule:edit。
func UpdateAlertRule(c *gin.Context) {
	var req dto.RuleControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	if req.Id <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, nil, "id 必填且须为正整数")
		return
	}
	// ToModel 负责全部字段校验；type 传入值只作校验载体，落库不使用。
	m, err := req.ToModel()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}

	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}

	result := db.WithContext(c.Request.Context()).
		Scopes(actions.Permission((&models.AlertRule{}).TableName(), actions.GetPermissionFromContext(c))).
		Model(&models.AlertRule{}).
		Where("id = ?", req.Id).
		Select("days", "usage_threshold", "webhook", "status", "update_by").
		Updates(models.AlertRule{
			Days:           m.Days,
			UsageThreshold: m.UsageThreshold,
			Webhook:        m.Webhook,
			Status:         m.Status,
			ControlBy:      commonmodels.ControlBy{UpdateBy: user.GetUserId(c)},
		})
	if result.Error != nil {
		response.Error(c, http.StatusInternalServerError, result.Error, "更新失败")
		return
	}
	if result.RowsAffected == 0 {
		response.Error(c, http.StatusForbidden, nil, "无权更新该数据")
		return
	}
	response.OK(c, req.Id, "更新成功")
}
