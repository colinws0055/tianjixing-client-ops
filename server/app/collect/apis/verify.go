// Package apis 外发凭码收集接口：/api/collect 公开组（凭码即凭证，免
// JWT，gin.H 直写风格，与 /api/client 组同口径）+ /api/v1/collect-link
// 内部管理（response 包常规口径）。
package apis

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/collect/service"
)

// Verify 公开验码（PRD F10 外发通道）。
//
//	POST /api/collect/verify  body {"code": "..."}
//
// 免 JWT：凭码即凭证。成功回 {code:200, projectId, projectName,
// items:[{itemId,itemName,status}]}；凭码不存在/已撤销/已过期一律
// 404 {"code":404,"msg":"凭码无效或已失效"}，同文案不泄露细节。
func Verify(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "凭码必填"})
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "数据库连接获取失败"})
		return
	}
	res, err := service.VerifyCode(db.WithContext(c.Request.Context()), strings.TrimSpace(req.Code), time.Now())
	if err != nil {
		if errors.Is(err, service.ErrInvalidCode) {
			c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": service.ErrInvalidCode.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code":        http.StatusOK,
		"projectId":   res.ProjectId,
		"projectName": res.ProjectName,
		"items":       res.Items,
	})
}
