package apis

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/contract/service"
	dto "tianjixing/client-ops/app/contract/service/dto"
	"tianjixing/client-ops/common/actions"
	commondto "tianjixing/client-ops/common/dto"
)

// ListContracts 分页查询合同，按客户数据范围过滤。
func ListContracts(c *gin.Context) {
	var req dto.ContractSearch
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("customer", actions.GetPermissionFromContext(c))
	list, count, err := service.ListContracts(db.WithContext(c.Request.Context()), scope,
		[]func(*gorm.DB) *gorm.DB{commondto.MakeCondition(req.GetNeedSearch())},
		commondto.Paginate(req.GetPageSize(), req.GetPageIndex()))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	response.PageOK(c, &list, int(count), req.GetPageIndex(), req.GetPageSize(), "查询成功")
}

// GetContract 查询单条合同，范围外或不存在返回 404。
func GetContract(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "合同ID 必须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("customer", actions.GetPermissionFromContext(c))
	m, err := service.GetContract(db.WithContext(c.Request.Context()), id, scope)
	switch {
	case errors.Is(err, service.ErrContractNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
	default:
		response.OK(c, m, "查询成功")
	}
}

// CreateContract 新增合同，挂靠客户须在调用方范围内，范围外返回 404。
func CreateContract(c *gin.Context) {
	var req dto.ContractControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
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
	scope := actions.Permission("customer", actions.GetPermissionFromContext(c))
	err = service.CreateContract(db.WithContext(c.Request.Context()), m, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrCustomerNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "创建失败")
	default:
		response.OK(c, m.ContractId, "创建成功")
	}
}

// DeleteContract 删除合同，合同或其客户在范围外返回 404。
func DeleteContract(c *gin.Context) {
	var req dto.ContractById
	if err := req.Bind(c); err != nil || req.Id <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "合同ID 必须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("customer", actions.GetPermissionFromContext(c))
	err = service.DeleteContract(db.WithContext(c.Request.Context()), req.Id, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrContractNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "删除失败")
	default:
		response.OK(c, req.Id, "删除成功")
	}
}

// UpdateContract 编辑合同，原合同或改挂的目标客户在范围外返回 404。
func UpdateContract(c *gin.Context) {
	var req dto.ContractControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	m, err := req.ToModel()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	if m.ContractId <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, nil, "contractId 必填")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("customer", actions.GetPermissionFromContext(c))
	err = service.UpdateContract(db.WithContext(c.Request.Context()), m, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrContractNotFound), errors.Is(err, service.ErrCustomerNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "更新失败")
	default:
		response.OK(c, m.ContractId, "更新成功")
	}
}
