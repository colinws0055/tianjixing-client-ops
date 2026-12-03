package apis

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	auditservice "tianjixing/client-ops/app/audit/service"
	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/service"
	dto "tianjixing/client-ops/app/cloud/service/dto"
	"tianjixing/client-ops/common/actions"
)

// masterKeyHint 主密钥未配置/不合法时的固定文案：只描述配置位置与规格，
// 不带 err（err 不含敏感内容，但统一固定文案便于运维检索），不 panic。
const masterKeyHint = "AK 主密钥未配置或不合法（环境变量 AK_MASTER_KEY，须为 16/24/32 字节）"

// accountAuditValue 是 AK 审计的唯一出口：白名单物理隔离明文与密文列。
type accountAuditValue struct {
	AkTail   string     `json:"akTail"`
	Purpose  string     `json:"purpose"`
	ExpireAt *time.Time `json:"expireAt"`
	Status   int        `json:"status"`
}

func accountAuditFromModel(m *models.CloudAccount) accountAuditValue {
	return accountAuditValue{AkTail: m.AkTail, Purpose: m.Purpose, ExpireAt: m.ExpireAt, Status: m.Status}
}

func accountAuditFromItem(item *dto.AccountItem) accountAuditValue {
	return accountAuditValue{AkTail: item.AkTail, Purpose: item.Purpose, ExpireAt: item.ExpireAt, Status: item.Status}
}

func accountAuditTail(ak string) string {
	if len(ak) <= 4 {
		return ak
	}
	return ak[len(ak)-4:]
}

// recordAccountAudit 只记录白名单值；错误日志不带 old/new，避免密钥误入日志。
func recordAccountAudit(db *gorm.DB, event string, userId, objectId int, oldVal, newVal any) {
	if err := auditservice.Record(db, event, userId, "cloud_account", objectId, oldVal, newVal); err != nil {
		log.Errorf("操作审计写入失败 event=%s objectId=%d: %v", event, objectId, err)
	}
}

// encryptorFromEnv 每次请求从环境变量构造加密器（不缓存，运维热改即时生效）。
func encryptorFromEnv() (*service.Encryptor, error) {
	key, err := service.AKMasterKey()
	if err != nil {
		return nil, err
	}
	return service.NewEncryptor(key)
}

// GetAccountList 云账号列表（F12）。
//
//	GET /api/v1/cloud-account?customerId=&pageIndex=&pageSize=
//
// customerId 缺省列全部；响应只含元数据与末 4 位（AccountItem 物理隔离
// 密文列）。权限标识 cloud:account:list；写接口与列表同一数据权限 scope。
func GetAccountList(c *gin.Context) {
	var req dto.AccountSearch
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.CloudAccount{}).TableName(), actions.GetPermissionFromContext(c))
	list, count, err := service.ListAccounts(db.WithContext(c.Request.Context()), &req, scope)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	response.PageOK(c, list, int(count), req.GetPageIndex(), req.GetPageSize(), "查询成功")
}

// GetAccount 云账号详情（脱敏）。
//
//	GET /api/v1/cloud-account/:id
//
// 不存在/数据范围外 404。权限标识 cloud:account:query。
func GetAccount(c *gin.Context) {
	var req dto.AccountGetId
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "id 必填且须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.CloudAccount{}).TableName(), actions.GetPermissionFromContext(c))
	item, err := service.GetAccount(db.WithContext(c.Request.Context()), req.Id, scope)
	if errors.Is(err, service.ErrAccountNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	response.OK(c, item, "查询成功")
}

// AddAccount 创建云账号（F12）。
//
//	POST /api/v1/cloud-account
//	body {customerId, provider?, accessKey, secretKey, purpose?, expireAt?, status?}
//
// AK/SK 明文仅在本次请求生命周期内存在：主密钥先于读 body 校验（服务器
// 没配好就不碰任何明文），加密后即弃——不落日志、不进响应、不进任何 SQL
//（SQL 里只有密文与末 4 位）。响应只回 id。权限标识 cloud:account:add。
//
// 按 checklist/collect 模块惯例：错误不 Log.Errorf——err 按构造不含请求体
// 内容，但保持创建/更新路径零日志面是密钥红线的要求，代价由操作日志的
// 状态行（uri/user/状态码）兜底运维排查。
func AddAccount(c *gin.Context) {
	enc, err := encryptorFromEnv()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, nil, masterKeyHint)
		return
	}
	var req dto.AccountCreate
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
	operatorId := user.GetUserId(c)
	err = service.CreateAccount(db.WithContext(c.Request.Context()), m, req.AccessKey, req.SecretKey, enc, operatorId)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "创建失败")
		return
	}
	recordAccountAudit(db, auditservice.EventAkCreate, operatorId, m.Id, nil, accountAuditFromModel(m))
	response.OK(c, m.Id, "创建成功")
}

// UpdateAccount 编辑云账号（计划裁决）。
//
//	PUT /api/v1/cloud-account
//	body {id, purpose, expireAt, status, accessKey?, secretKey?}
//
// purpose/expireAt/status 总是写入；accessKey/secretKey 同时非空则重新
// 加密落库，同时为空不碰密文列。主密钥只在重置时需要——常规元数据编辑
// 不依赖 AK_MASTER_KEY。权限标识 cloud:account:edit。
func UpdateAccount(c *gin.Context) {
	var req dto.AccountUpdate
	if err := req.Bind(c); err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, "参数验证失败")
		return
	}
	fields, err := req.Validate()
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err, err.Error())
		return
	}
	var enc *service.Encryptor
	if fields.ResetAK != "" || fields.ResetSK != "" {
		enc, err = encryptorFromEnv()
		if err != nil {
			response.Error(c, http.StatusInternalServerError, nil, masterKeyHint)
			return
		}
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.CloudAccount{}).TableName(), actions.GetPermissionFromContext(c))
	oldItem, err := service.GetAccount(db.WithContext(c.Request.Context()), req.Id, scope)
	if errors.Is(err, service.ErrAccountNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	oldValue := accountAuditFromItem(oldItem)
	operatorId := user.GetUserId(c)
	err = service.UpdateAccount(db.WithContext(c.Request.Context()), fields, enc, operatorId, scope)
	if errors.Is(err, service.ErrAccountNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "更新失败")
		return
	}
	newValue := oldValue
	newValue.Purpose, newValue.ExpireAt, newValue.Status = fields.Purpose, fields.ExpireAt, fields.Status
	if fields.ResetAK != "" {
		newValue.AkTail = accountAuditTail(fields.ResetAK)
	}
	recordAccountAudit(db, auditservice.EventAkUpdate, operatorId, req.Id, oldValue, newValue)
	response.OK(c, req.Id, "更新成功")
}

// DeleteAccount 删除云账号：软删（ModelTime 自带 DeletedAt 毫秒标记），
// 行与密文不物理抹除，审计留痕。数据范围外的行视同不存在。
//
//	DELETE /api/v1/cloud-account  body {id}
//
// 权限标识 cloud:account:del。
func DeleteAccount(c *gin.Context) {
	var req dto.AccountDeleteId
	if err := req.Bind(c); err != nil || req.Id <= 0 {
		response.Error(c, http.StatusUnprocessableEntity, err, "id 必填且须为正整数")
		return
	}
	db, err := pkg.GetOrm(c)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	scope := actions.Permission((&models.CloudAccount{}).TableName(), actions.GetPermissionFromContext(c))
	oldItem, err := service.GetAccount(db.WithContext(c.Request.Context()), req.Id, scope)
	if errors.Is(err, service.ErrAccountNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "查询失败")
		return
	}
	err = service.DeleteAccount(db.WithContext(c.Request.Context()), req.Id, scope)
	if errors.Is(err, service.ErrAccountNotFound) {
		response.Error(c, http.StatusNotFound, err, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err, "删除失败")
		return
	}
	recordAccountAudit(db, auditservice.EventAkDelete, user.GetUserId(c), req.Id, accountAuditFromItem(oldItem), nil)
	response.OK(c, req.Id, "删除成功")
}
