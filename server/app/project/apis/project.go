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

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/project/models"
	"tianjixing/client-ops/app/project/service"
	dto "tianjixing/client-ops/app/project/service/dto"
	"tianjixing/client-ops/common/actions"
)

// ProjectDetail 项目详情：项目字段加该项目的交付清单（只读）。
type ProjectDetail struct {
	models.Project
	Checklist []checklistmodels.ChecklistItem `json:"checklist"`
}

// CreateProject 新建项目，并在同一事务内生成交付清单。
func CreateProject(c *gin.Context) {
	var req dto.ProjectControl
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
	if err := service.CreateProject(db.WithContext(c.Request.Context()), m, user.GetUserId(c)); err != nil {
		response.Error(c, http.StatusInternalServerError, err, "创建失败")
		return
	}
	response.OK(c, m.ProjectId, "创建成功")
}

// UpdateProject 编辑项目。形态变化时重新生成清单。
func UpdateProject(c *gin.Context) {
	var req dto.ProjectControl
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	m, err := req.ToModel()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	if m.ProjectId <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, nil, "projectId 必填")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("project", actions.GetPermissionFromContext(c))
	err = service.UpdateProject(db.WithContext(c.Request.Context()), m, user.GetUserId(c), scope)
	if errors.Is(err, service.ErrProjectNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "更新失败")
		return
	}
	response.OK(c, m.ProjectId, "更新成功")
}

// ChangeProjectStatus 状态流转，非法流转返回 422。
func ChangeProjectStatus(c *gin.Context) {
	var req dto.ProjectStatusControl
	if err := req.Bind(c); err != nil || req.ProjectId <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "projectId 必填且须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission("project", actions.GetPermissionFromContext(c))
	err = service.Transition(db.WithContext(c.Request.Context()), req.ProjectId, req.Status, user.GetUserId(c), scope)
	switch {
	case errors.Is(err, service.ErrProjectNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrIllegalTransition):
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case errors.Is(err, service.ErrChecklistIncomplete):
		// 信息含缺失项名列表，原样透出给前端展示。
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "状态流转失败")
	default:
		response.OK(c, req.Status, "状态已更新")
	}
}

// GetProject 项目详情，附带该项目的交付清单。
func GetProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		response.Error(c, http.StatusBadRequest, err, "id 必须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	ctx := db.WithContext(c.Request.Context())
	scope := actions.Permission("project", actions.GetPermissionFromContext(c))
	var detail ProjectDetail
	err = ctx.Scopes(scope).Where("project_id = ?", id).First(&detail.Project).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Error(c, http.StatusNotFound, err, "查看对象不存在或无权查看")
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查看失败")
		return
	}
	if err := ctx.Where("project_id = ?", id).Order("sort asc").Find(&detail.Checklist).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查看失败")
		return
	}
	response.OK(c, detail, "查询成功")
}
