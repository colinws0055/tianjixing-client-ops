package apis

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/customer/service"
	dto "tianjixing/client-ops/app/customer/service/dto"
	"tianjixing/client-ops/common/actions"
)

// ConvertLead 线索转化为客户，非法状态返回 422，范围外或不存在返回 404。
func ConvertLead(c *gin.Context) {
	var req dto.ConvertReq
	if err := req.Bind(c); err != nil || req.LeadId <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "leadId 必填且须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("lead", actions.GetPermissionFromContext(c))
	customerId, err := service.ConvertLead(db.WithContext(c.Request.Context()), req.LeadId, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrLeadNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrLeadAlreadyConverted), errors.Is(err, service.ErrLeadMerged), errors.Is(err, service.ErrPhoneTaken):
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "线索转化失败")
	default:
		response.OK(c, customerId, "转化成功")
	}
}

// CreateContact 新增联系人，手机号全库唯一，冲突返回 422，挂到范围外客户下返回 404。
func CreateContact(c *gin.Context) {
	var req dto.ContactControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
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
	err = service.CreateContact(db.WithContext(c.Request.Context()), m, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrCustomerNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrPhoneTaken):
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "创建失败")
	default:
		response.OK(c, m.ContactId, "创建成功")
	}
}

// UpdateContact 编辑联系人，手机号全库唯一（排除自身），冲突返回 422，范围外返回 404。
func UpdateContact(c *gin.Context) {
	var req dto.ContactControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	m, err := req.ToModel()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	if m.ContactId <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, nil, "contactId 必填")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("customer_contact", actions.GetPermissionFromContext(c))
	err = service.UpdateContact(db.WithContext(c.Request.Context()), m, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrContactNotFound), errors.Is(err, service.ErrCustomerNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrPhoneTaken):
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "更新失败")
	default:
		response.OK(c, m.ContactId, "更新成功")
	}
}
