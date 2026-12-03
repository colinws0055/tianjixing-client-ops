package apis

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	checklistservice "tianjixing/client-ops/app/checklist/service"
	uploadmodels "tianjixing/client-ops/app/upload/models"
	uploadservice "tianjixing/client-ops/app/upload/service"
	"tianjixing/client-ops/config"
)

// maxUploadBody 单个上传请求体上限，与内部代录/外发收集同口径：20MB 文件
// 本体 + 64KB multipart 封装开销。请求体在 multipart 解析之前就先被
// http.MaxBytesReader 截住——Save 层的 fh.Size 校验之后还有，双保险。
const maxUploadBody = uploadservice.MaxFileSize + 64<<10

// clientItemScope 客户端归属 scope：清单项所属项目的 customer_id 须等于
// 登录客户（清单项 → 项目 → customer_id 归属链）。这是客户端的归属过滤，
// 不是内部数据权限。
//
// 子查询写死 deleted_at = 0：子查询是原生 SQL，不经模型的语句构建器，
// 模型级软删条件不会自动带上；project 的软删标记是毫秒时间戳、0 为存活
//（见 common/models ModelTime），显式排除已删项目与列表/详情的口径一致。
func clientItemScope(customerId int) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(
			"project_id IN (SELECT project_id FROM project WHERE customer_id = ? AND deleted_at = 0)",
			customerId,
		)
	}
}

// ownedItem 校验清单项归属于登录客户（清单项 → 项目 → customer_id）：
// 不存在与越权统一回 checklistservice.ErrItemNotFound（404 同文案的哨兵），
// 其他查询错误原样返回交调用方按 500 处理。
func ownedItem(db *gorm.DB, id, customerId int) error {
	var item checklistmodels.ChecklistItem
	err := db.Scopes(clientItemScope(customerId)).Where("id = ?", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return checklistservice.ErrItemNotFound
	}
	return err
}

// UploadItemFile 客户端上传资料归档到清单项（F11）。
//
//	POST /api/client/checklist-item/:id/file  multipart 字段名 file
//
// 先按「清单项 → 项目 → customer_id」链校验归属（不存在与越权统一 404
// 同文案，先于任何落盘动作），再复用 ArchiveFile 原子归档：channel=
// miniapp、uploader=claims.ContactID（客户联系人 ID，按通道解释），
// 归档成功清单项状态置「已收集」。413 映射与内部代录/外发收集同口径。
func UploadItemFile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "id 必须为正整数"})
		return
	}
	// 双保险：请求体先于 multipart 解析被限（参照内部代录 upload.go）。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBody)

	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	// 归属校验前置：越权视同不存在。
	if err := ownedItem(db, id, int(claims.CustomerID)); err != nil {
		if errors.Is(err, checklistservice.ErrItemNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": checklistservice.ErrItemNotFound.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}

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

	err = checklistservice.ArchiveFile(db, id, fh,
		config.ExtConfig.Upload.Root(), uploadmodels.ChannelMiniapp, int(claims.ContactID))
	switch {
	case errors.Is(err, checklistservice.ErrItemNotFound):
		// 归档侧复检落空（校验后到提交之间清单项被删）。
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": checklistservice.ErrItemNotFound.Error()})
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

// ConfirmItem 客户端确认清单项（F11）：仅「已收集」→「已确认」，其他状态 422。
//
//	PUT /api/client/checklist-item/:id/confirm
//
// 先归属校验（清单项 → 项目 → customer_id，越权 404 同文案），再复用
// checklist 服务的 ConfirmItem 并传同一归属 scope（服务内二次校验 +
// 原状态守卫，并发下状态已被他人改动则拒绝而非静默覆盖）。
func ConfirmItem(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "msg": "id 必须为正整数"})
		return
	}
	claims, db, ok := customerContext(c)
	if !ok {
		return
	}
	scope := clientItemScope(int(claims.CustomerID))
	// 归属校验前置：越权视同不存在，先于状态判断（B 对 A 的项回 404
	// 而非 422，不泄露对方清单项的状态）。
	if err := ownedItem(db, id, int(claims.CustomerID)); err != nil {
		if errors.Is(err, checklistservice.ErrItemNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": checklistservice.ErrItemNotFound.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "查询失败"})
		return
	}

	err = checklistservice.ConfirmItem(db, id, 0, scope)
	switch {
	case errors.Is(err, checklistservice.ErrItemNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "msg": checklistservice.ErrItemNotFound.Error()})
	case errors.Is(err, checklistservice.ErrInvalidStatus):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": http.StatusUnprocessableEntity, "msg": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "msg": "确认失败"})
	default:
		c.JSON(http.StatusOK, gin.H{"code": http.StatusOK, "msg": "清单项已确认"})
	}
}
