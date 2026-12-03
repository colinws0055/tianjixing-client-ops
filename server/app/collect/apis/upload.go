package apis

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	checklistservice "tianjixing/client-ops/app/checklist/service"
	"tianjixing/client-ops/app/collect/service"
	uploadservice "tianjixing/client-ops/app/upload/service"
	"tianjixing/client-ops/config"
)

// maxUploadBody 单个上传请求体的上限，与内部代录同口径：20MB 文件本体 +
// 64KB multipart 封装开销。请求体在 multipart 解析之前就先被
// http.MaxBytesReader 截住——Save 层的 fh.Size 校验之后还有，这里是双保险。
const maxUploadBody = uploadservice.MaxFileSize + 64<<10

// Upload 外发通道上传（PRD F10）。
//
//	POST /api/collect/upload  multipart 字段：code、itemId、file
//
// 校验凭码有效 + 清单项属于该链接的项目（否则 404，与凭码失效同文案），
// 复用 ArchiveFile 归档（channel=collect，uploader=0：外发通道无内部
// 操作人），归档成功清单项状态置「已收集」。
func Upload(c *gin.Context) {
	// 双保险：请求体先于 multipart 解析被限。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBody)

	fh, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"code": http.StatusRequestEntityTooLarge,
				"msg":  uploadservice.ErrFileTooLarge.Error(),
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "file 字段必填"})
		return
	}
	code := strings.TrimSpace(c.PostForm("code"))
	itemId, idErr := strconv.Atoi(c.PostForm("itemId"))
	if code == "" || idErr != nil || itemId <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "code 与 itemId 必填"})
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "数据库连接获取失败"})
		return
	}
	err = service.UploadForCode(db.WithContext(c.Request.Context()), code, itemId, fh,
		config.ExtConfig.Upload.Root(), time.Now())
	switch {
	case errors.Is(err, service.ErrInvalidCode):
		// 凭码失效与清单项不属于该项目共用 404 同文案，不泄露细节。
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": service.ErrInvalidCode.Error()})
	case errors.Is(err, checklistservice.ErrItemNotFound):
		// 归档侧复检落空（校验后到提交之间清单项被删）。
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": err.Error()})
	case errors.Is(err, checklistservice.ErrOriginalNameTooLong),
		errors.Is(err, uploadservice.ErrExtensionNotAllowed),
		errors.Is(err, uploadservice.ErrFileTooLarge),
		errors.Is(err, uploadservice.ErrIllegalName):
		// 类别化错误：文案不回显原始文件名。
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": http.StatusUnprocessableEntity, "msg": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "上传失败"})
	default:
		c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "msg": "上传成功"})
	}
}
