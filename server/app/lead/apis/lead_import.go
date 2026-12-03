package apis

import (
	"bytes"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"tianjixing/client-ops/app/lead/models"
	"tianjixing/client-ops/app/lead/service"
	"tianjixing/client-ops/common/actions"
)

// ImportLeads 批量导入线索。合法行入库，失败行随回执返回行号与原因。
func ImportLeads(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		response.Error(c, http.StatusBadRequest, err, "请上传 Excel 文件（字段名 file）")
		return
	}
	src, err := fh.Open()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "文件读取失败")
		return
	}
	defer src.Close()

	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.Lead{}).TableName(), actions.GetPermissionFromContext(c))
	result, err := service.ImportLeads(db.WithContext(c.Request.Context()), src, user.GetUserId(c), scope)
	var formatErr *service.ImportFormatError
	if errors.As(err, &formatErr) {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "导入写入失败")
		return
	}
	response.OK(c, result, "导入完成")
}

// LeadImportTemplate 下载带表头的空模板。
func LeadImportTemplate(c *gin.Context) {
	body, err := service.BuildTemplate()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "模板生成失败")
		return
	}
	c.Header("Content-Disposition", `attachment; filename="lead_import_template.xlsx"`)
	c.DataFromReader(http.StatusOK, int64(len(body)),
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		bytes.NewReader(body), nil)
}
