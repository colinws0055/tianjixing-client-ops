package apis

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/lead/models"
	"tianjixing/client-ops/app/lead/service"
	"tianjixing/client-ops/common/actions"
)

// LeadStatsReq 来源统计的筛选参数，日期为 YYYY-MM-DD，按 lead.CreatedAt 筛选，两端均含当日。
type LeadStatsReq struct {
	StartDate string `form:"startDate"`
	EndDate   string `form:"endDate"`
}

// LeadSourceStats 按来源渠道统计线索量与转化率。
// 统计口径受数据权限约束：调用方数据范围外的线索不计入，统计结果即为其可见范围内的数字。
func LeadSourceStats(c *gin.Context) {
	var req LeadStatsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	start, end, err := parseStatsRange(req.StartDate, req.EndDate)
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.Lead{}).TableName(), actions.GetPermissionFromContext(c))
	stats, err := service.StatsBySource(db.WithContext(c.Request.Context()), start, end, scope)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "统计查询失败")
		return
	}
	response.OK(c, stats, "查询成功")
}

// parseStatsRange 把 YYYY-MM-DD 解析为 [start, end) 半开区间：endDate 含当日，故 end 取次日零点。空串表示不限。
func parseStatsRange(startDate, endDate string) (*time.Time, *time.Time, error) {
	var start, end *time.Time
	if startDate != "" {
		t, err := time.ParseInLocation("2006-01-02", startDate, time.Local)
		if err != nil {
			return nil, nil, errStatsDate
		}
		start = &t
	}
	if endDate != "" {
		t, err := time.ParseInLocation("2006-01-02", endDate, time.Local)
		if err != nil {
			return nil, nil, errStatsDate
		}
		next := t.AddDate(0, 0, 1)
		end = &next
	}
	return start, end, nil
}

var errStatsDate = errors.New("日期格式应为 YYYY-MM-DD")
