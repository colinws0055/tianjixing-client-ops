package apis

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/service"
	dto "tianjixing/client-ops/app/cloud/service/dto"
	"tianjixing/client-ops/common/actions"
)

// GetResourceList 云资源内部列表（F14 费用双价）。
//
//	GET /api/v1/cloud-resource?type=&customerId=&pageIndex=&pageSize=
//
// 内部接口：ResourceItem 含成本/售价/差价（红线：成本字段只出现在
// /api/v1/* 内部 DTO；客户侧 R2-8 用独立的 ClientResourceItem）。
// 权限标识 cloud:resource:list。
func GetResourceList(c *gin.Context) {
	var req dto.ResourceSearch
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.CloudResource{}).TableName(), actions.GetPermissionFromContext(c))
	list, count, err := service.ListResources(db.WithContext(c.Request.Context()), &req, scope)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	response.PageOK(c, list, int(count), req.GetPageIndex(), req.GetPageSize(), "查询成功")
}

// SetResourcePrice 设置云资源售价（F14）。
//
//	PUT /api/v1/cloud-resource/price body {"resourceId":1,"salePrice":88.5}
//
// salePrice ≥ 0（负数 422）；只改 sale_price（同步任务不覆盖该列），
// 落库后返回更新行（含按新售价算的差价）。不存在/数据范围外 404。
// 权限标识 cloud:resource:price。
func SetResourcePrice(c *gin.Context) {
	var req dto.ResourcePriceSet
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
	scope := actions.Permission((&models.CloudResource{}).TableName(), actions.GetPermissionFromContext(c))
	item, err := service.SetResourcePrice(db.WithContext(c.Request.Context()), req.ResourceId, req.SalePrice, user.GetUserId(c), scope)
	if errors.Is(err, service.ErrResourceNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "设置失败")
		return
	}
	response.OK(c, item, "设置成功")
}
