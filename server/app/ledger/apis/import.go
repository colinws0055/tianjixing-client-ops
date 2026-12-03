// Package apis 台账一次性导入接口（PRD F21）：三个导入 handler 与三个
// 模板下载 handler。multipart 处理与错误映射以 lead 导入
// （app/lead/apis/lead_import.go）为参照：表头/格式错误返回 422，
// 写入失败返回 500，成功返回导入回执。
package apis

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/ledger/service"
)

// runImport 台账导入的公共骨架：取上传文件（字段名 file）与数据库连接，
// 调用具体的导入函数并统一错误映射。
func runImport(c *gin.Context, call func(db *gorm.DB, r io.Reader, createBy int) (service.ImportResult, error)) {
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
	result, err := call(db.WithContext(c.Request.Context()), src, user.GetUserId(c))
	var formatErr *service.ImportFormatError
	if errors.As(err, &formatErr) {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "导入写入失败")
		return
	}
	// 导入即新建、不查重，重复上传会产生重复数据，成功消息一并提示。
	response.OK(c, result, "导入完成（导入即新建，重复上传会产生重复数据）")
}

// sendTemplate 台账模板下载的公共骨架。
func sendTemplate(c *gin.Context, filename string, body []byte, err error) {
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "模板生成失败")
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.DataFromReader(http.StatusOK, int64(len(body)),
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		bytes.NewReader(body), nil)
}

// ImportCustomers 导入客户台账：合法行各建客户与联系人一行，失败行随回执返回行号与原因。
// @Summary 导入客户台账
// @Tags 台账导入
// @Accept multipart/form-data
// @Param file formData file true "客户台账 xlsx"
// @Success 200 {object} response.Response
// @Router /api/v1/ledger-import/customer [post]
// @Security Bearer
func ImportCustomers(c *gin.Context) {
	runImport(c, service.ImportCustomers)
}

// ImportContracts 导入合同台账：客户公司名精确匹配客户，失败行随回执返回行号与原因。
// @Summary 导入合同台账
// @Tags 台账导入
// @Accept multipart/form-data
// @Param file formData file true "合同台账 xlsx"
// @Success 200 {object} response.Response
// @Router /api/v1/ledger-import/contract [post]
// @Security Bearer
func ImportContracts(c *gin.Context) {
	runImport(c, service.ImportContracts)
}

// ImportResources 导入云资源台账：云账号按客户公司名+账号ID双匹配，失败行随回执返回行号与原因。
// @Summary 导入云资源台账
// @Tags 台账导入
// @Accept multipart/form-data
// @Param file formData file true "云资源台账 xlsx"
// @Success 200 {object} response.Response
// @Router /api/v1/ledger-import/resource [post]
// @Security Bearer
func ImportResources(c *gin.Context) {
	runImport(c, service.ImportResources)
}

// CustomerTemplate 下载客户台账导入模板。
// @Summary 下载客户台账模板
// @Tags 台账导入
// @Success 200 {file} file
// @Router /api/v1/ledger-import/customer/template [get]
// @Security Bearer
func CustomerTemplate(c *gin.Context) {
	body, err := service.BuildCustomerTemplate()
	sendTemplate(c, "ledger_customer_template.xlsx", body, err)
}

// ContractTemplate 下载合同台账导入模板。
// @Summary 下载合同台账模板
// @Tags 台账导入
// @Success 200 {file} file
// @Router /api/v1/ledger-import/contract/template [get]
// @Security Bearer
func ContractTemplate(c *gin.Context) {
	body, err := service.BuildContractTemplate()
	sendTemplate(c, "ledger_contract_template.xlsx", body, err)
}

// ResourceTemplate 下载云资源台账导入模板。
// @Summary 下载云资源台账模板
// @Tags 台账导入
// @Success 200 {file} file
// @Router /api/v1/ledger-import/resource/template [get]
// @Security Bearer
func ResourceTemplate(c *gin.Context) {
	body, err := service.BuildResourceTemplate()
	sendTemplate(c, "ledger_resource_template.xlsx", body, err)
}
