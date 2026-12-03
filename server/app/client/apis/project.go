// Package apis 客户端（微信小程序）接口。
package apis

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	clientmw "tianjixing/client-ops/app/client/middleware"
	checklistmodels "tianjixing/client-ops/app/checklist/models"
	projectmodels "tianjixing/client-ops/app/project/models"
)

// errProjectNotFound 项目不存在或非本客户项目。不存在与越权统一 404 同
// 文案（与 R2-5 收集页「凭码无效或已失效」同口径）：不向客户端泄露
//「项目存在但不属于你」这一事实。
var errProjectNotFound = errors.New("项目不存在或无权访问")

// clientProjectRow 项目列表行与详情主体共用的回执形状（F11 接口契约）：
// 只含这四个字段——customerId/contractId/owner 等内部管理字段不下发。
type clientProjectRow struct {
	ProjectId   int    `json:"projectId"`
	ProjectName string `json:"projectName"`
	Status      string `json:"status"`
	Forms       string `json:"forms"`
}

// clientItemRow 详情里的清单项行（F11 接口契约，逐字）。
type clientItemRow struct {
	ItemId   int    `json:"itemId"`
	ItemName string `json:"itemName"`
	Form     string `json:"form"`
	Status   string `json:"status"`
}

// customerContext 取客户业务 claims 与带请求上下文的库句柄，失败时已
// 写好响应、返回 ok=false 让调用方直接 return。claims 已由客户端 JWT
// 中间件验签，是可信来源：归属校验用 CustomerID 直查 project 表，
// 不回查联系人表（R2 计划裁决）。
func customerContext(c *gin.Context) (clientmw.CustomerClaims, *gorm.DB, bool) {
	claims, ok := clientmw.GetCustomerClaims(c)
	if !ok {
		// 中间件之后 claims 仍缺失属不可达分支，与 ping 同口径防御性 401。
		c.JSON(http.StatusUnauthorized, gin.H{"code": http.StatusUnauthorized, "msg": "未登录或登录已过期"})
		return clientmw.CustomerClaims{}, nil, false
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "数据库连接获取失败"})
		return clientmw.CustomerClaims{}, nil, false
	}
	return claims, db.WithContext(c.Request.Context()), true
}

// ListProjects 名下项目列表（F11）。
//
//	GET /api/client/projects → {code:200, list:[{projectId, projectName, status, forms}]}
//
// 只按 claims.CustomerID 过滤 project 表（软删行由模型自动排除），
// 名下无项目返回空数组而非 null。
func ListProjects(c *gin.Context) {
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	var projects []projectmodels.Project
	if err := db.Where("customer_id = ?", claims.CustomerID).
		Order("project_id asc").Find(&projects).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}
	list := make([]clientProjectRow, 0, len(projects))
	for _, p := range projects {
		list = append(list, clientProjectRow{
			ProjectId:   p.ProjectId,
			ProjectName: p.ProjectName,
			Status:      p.Status,
			Forms:       p.Forms,
		})
	}
	c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "list": list})
}

// GetProject 项目详情（含交付清单，F11）。
//
//	GET /api/client/projects/:id
//	→ {code:200, projectId, projectName, status, forms, items:[{itemId, itemName, form, status}]}
//
// 归属校验：project_id + customer_id 双条件直查 project 表，不存在与
// 越权统一 404 同文案（errProjectNotFound）；清单项按 Sort（并列按 Id）
// 排序，与收集页 verify 同口径。
func GetProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "id 必须为正整数"})
		return
	}
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	var p projectmodels.Project
	if err := db.Where("project_id = ? AND customer_id = ?", id, claims.CustomerID).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": errProjectNotFound.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}
	var items []checklistmodels.ChecklistItem
	if err := db.Where("project_id = ?", p.ProjectId).
		Order("sort asc").Order("id asc").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}
	rows := make([]clientItemRow, 0, len(items))
	for _, it := range items {
		rows = append(rows, clientItemRow{
			ItemId:   it.Id,
			ItemName: it.ItemName,
			Form:     it.Form,
			Status:   it.Status,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"code":        http.StatusOK,
		"projectId":   p.ProjectId,
		"projectName": p.ProjectName,
		"status":      p.Status,
		"forms":       p.Forms,
		"items":       rows,
	})
}
