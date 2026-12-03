// Package apis 客户端（微信小程序）接口。
package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"

	clientmw "tianjixing/client-ops/app/client/middleware"
)

// Ping 受保护的联调端点：回显 claims 中的 ContactID，用于验证
// 客户端 JWT 链路（签发 → 验签 → claims 读取）端到端可用。
//
//	GET /api/client/ping
func Ping(c *gin.Context) {
	claims, ok := clientmw.GetCustomerClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"code": http.StatusUnauthorized,
			"msg":  "未登录或登录已过期",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code":       http.StatusOK,
		"contact_id": claims.ContactID,
	})
}
