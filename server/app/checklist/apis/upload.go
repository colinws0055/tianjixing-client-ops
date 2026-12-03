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

	"tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/checklist/service"
	uploadmodels "tianjixing/client-ops/app/upload/models"
	uploadservice "tianjixing/client-ops/app/upload/service"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/config"
)

// maxUploadBody 单个上传请求体的上限：20MB 文件本体 + 64KB multipart 封装
// 开销（boundary、part 头、随附表单字段）。请求体在 multipart 解析之前就先
// 被 http.MaxBytesReader 截住——Save 层的 fh.Size 校验之后还有，这里是双保险。
const maxUploadBody = uploadservice.MaxFileSize + 64<<10

// UploadChecklistItemFile 内部代录：员工把资料上传归档到清单项（F10 内部通道）。
//
// POST /api/v1/checklist-item/:id/file，multipart 字段名 file，通道 internal，
// uploader 为当前登录用户。数据权限 scope 与列表接口一致：清单项不存在或
// 数据范围外一律 404，查到后带 itemId 调 service.ArchiveFile（归档侧对
// 存在性再校验一次，覆盖查到后到提交之间清单项被删的窗口）。
// 权限标识 checklist:item:upload，对应 sys_menu/sys_api 种子统一在 R2-M 写入；
// 种子就位前 Casbin 未授权返回 403 属预期。
func UploadChecklistItemFile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		response.Error(c, http.StatusBadRequest, err, "id 必须为正整数")
		return
	}

	// 双保险：请求体先于 multipart 解析被限。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBody)

	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}

	// 权限/归属校验前置：用自己的数据权限 scope 查清单项，数据范围外视同不存在。
	scope := actions.Permission((&models.ChecklistItem{}).TableName(), actions.GetPermissionFromContext(c))
	var item models.ChecklistItem
	if err := db.Scopes(scope).Where("id = ?", id).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusNotFound, err, service.ErrItemNotFound.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}

	fh, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Error(c, http.StatusRequestEntityTooLarge, err, uploadservice.ErrFileTooLarge.Error())
			return
		}
		response.Error(c, http.StatusBadRequest, err, "file 字段必填")
		return
	}

	err = service.ArchiveFile(db.WithContext(c.Request.Context()), id, fh,
		config.ExtConfig.Upload.Root(), uploadmodels.ChannelInternal, user.GetUserId(c))
	switch {
	case errors.Is(err, service.ErrItemNotFound):
		response.Error(c, http.StatusNotFound, err, err.Error())
	case errors.Is(err, service.ErrOriginalNameTooLong),
		errors.Is(err, uploadservice.ErrExtensionNotAllowed),
		errors.Is(err, uploadservice.ErrFileTooLarge),
		errors.Is(err, uploadservice.ErrIllegalName):
		// 类别化错误：文案不回显原始文件名。
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, err, "上传失败")
	default:
		response.OK(c, item.Id, "上传成功")
	}
}
