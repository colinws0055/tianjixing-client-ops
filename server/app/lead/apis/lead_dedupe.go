package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/lead/models"
	"tianjixing/client-ops/app/lead/service"
	dto "tianjixing/client-ops/app/lead/service/dto"
	"tianjixing/client-ops/common/actions"
)

// CreateLeadResult 新建线索的回执：线索已落库，duplicates 为命中的既有线索（不阻断入库）。
type CreateLeadResult struct {
	LeadId     int                     `json:"leadId"`
	Duplicates []service.LeadDuplicate `json:"duplicates"`
}

// LeadMergeReq 合并请求：把 dupId 并入 mainId。
type LeadMergeReq struct {
	MainId int `json:"mainId" binding:"required"`
	DupId  int `json:"dupId" binding:"required"`
}

// CreateLead 新建线索：落库前查重，命中结果随回执返回。
func CreateLead(c *gin.Context) {
	var req dto.LeadControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	object, err := req.ToModel()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	tx := db.WithContext(c.Request.Context())
	scope := actions.Permission((&models.Lead{}).TableName(), actions.GetPermissionFromContext(c))

	cands, err := service.FindDuplicates(tx, object.CompanyName, object.Phone, 0, scope)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查重失败")
		return
	}
	object.SetCreateBy(user.GetUserId(c))
	if err := tx.Create(object).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, err, "创建失败")
		return
	}
	result := CreateLeadResult{
		LeadId:     object.LeadId,
		Duplicates: service.DescribeDuplicates(cands, object.CompanyName, object.Phone),
	}
	response.OK(c, result, "创建成功")
}

// MergeLead 合并两条线索：dup 的跟进记录迁到 main，dup 标记为已合并。
func MergeLead(c *gin.Context) {
	var req LeadMergeReq
	if err := c.ShouldBind(&req); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.Lead{}).TableName(), actions.GetPermissionFromContext(c))
	if err := service.MergeLeads(db.WithContext(c.Request.Context()), req.MainId, req.DupId, user.GetUserId(c), scope); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	response.OK(c, req.MainId, "合并成功")
}
