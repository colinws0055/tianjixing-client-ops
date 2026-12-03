package apis

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/response"
)

// RequireProjectId 要求查询参数 projectId 为正整数，否则返回 400 并终止请求。
//
// 清单项只能按项目查询：不带 projectId 会返回全部项目的清单，故在进入通用查询前拦截。
func RequireProjectId() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.Atoi(c.Query("projectId"))
		if err != nil || id <= 0 {
			response.Error(c, http.StatusBadRequest, err, "projectId 必填且须为正整数")
			c.Abort()
			return
		}
		c.Next()
	}
}
