package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/audit/models"
	"tianjixing/client-ops/app/audit/service/dto"
	"tianjixing/client-ops/common/middleware/handler"
)

func openAuditDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatalf("automigrate audit_log: %v", err)
	}
	return db
}

// Record 将 old/new 独立序列化为 JSON；nil 必须是字面量 null 而非空串。
func TestRecordSerializesValuesAndNil(t *testing.T) {
	db := openAuditDB(t)
	oldValue := map[string]any{"salePrice": 66.5}
	if err := Record(db, EventPriceSet, 7, "cloud_resource", 11, oldValue, nil); err != nil {
		t.Fatalf("Record: %v", err)
	}
	var row models.AuditLog
	if err := db.First(&row).Error; err != nil {
		t.Fatalf("读取审计行: %v", err)
	}
	if row.Event != "price_set" || row.UserId != 7 || row.ObjectType != "cloud_resource" || row.ObjectId != 11 {
		t.Errorf("审计定位字段 = %+v", row)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(row.OldValue), &decoded); err != nil || decoded["salePrice"] != 66.5 {
		t.Errorf("old_value = %q, want salePrice=66.5 的 JSON", row.OldValue)
	}
	if row.NewValue != "null" {
		t.Errorf("new_value = %q, want null", row.NewValue)
	}
}

// 不可序列化值须返回错误且不写行；调用方因此可只记日志而继续业务。
func TestRecordSerializationFailureReturnsErrorWithoutRow(t *testing.T) {
	db := openAuditDB(t)
	if err := Record(db, EventAkUpdate, 7, "cloud_account", 3, make(chan int), map[string]any{"status": 2}); err == nil {
		t.Fatal("channel 应导致 JSON 序列化错误")
	}
	var count int64
	if err := db.Model(&models.AuditLog{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("序列化失败后写入 %d 行, want 0", count)
	}
}

// event/objectId/userId 三条件与分页共同生效，count 是过滤后的总数。
func TestListFiltersAndPaginates(t *testing.T) {
	db := openAuditDB(t)
	rows := []struct {
		event    string
		userId   int
		objectId int
	}{
		{EventAkCreate, 7, 11},
		{EventAkUpdate, 7, 11},
		{EventAkUpdate, 8, 11},
		{EventAkUpdate, 7, 12},
		{EventLogin, 7, 7},
	}
	for _, row := range rows {
		if err := Record(db, row.event, row.userId, "cloud_account", row.objectId, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	req := &dto.LogSearch{Event: EventAkUpdate, ObjectId: 11, UserId: 7}
	req.PageIndex, req.PageSize = 1, 1
	list, count, err := List(db, req)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if count != 1 || len(list) != 1 || list[0].Event != EventAkUpdate || list[0].ObjectId != 11 || list[0].UserId != 7 {
		t.Fatalf("三条件过滤结果 count=%d list=%+v, want 一行 ak_update/11/7", count, list)
	}

	req = &dto.LogSearch{Event: EventAkUpdate}
	req.PageIndex, req.PageSize = 2, 2
	list, count, err = List(db, req)
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 || len(list) != 1 {
		t.Fatalf("event=ak_update 第 2 页 count=%d len=%d, want 3/1", count, len(list))
	}
}

// 内部登录成功经后置钩子落 login；old/new 都是 null，客户登录不在此路径。
func TestInternalLoginSuccessWritesAuditLog(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openAuditDB(t)
	if err := db.AutoMigrate(&handler.SysUser{}, &handler.SysRole{}); err != nil {
		t.Fatalf("automigrate 登录表: %v", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("audit-test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := handler.SysUser{UserId: 42, Username: "audit-admin", Password: string(hash), RoleId: 9, Status: "2"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&handler.SysRole{RoleId: 9, RoleName: "审计测试角色", RoleKey: "audit-test", Status: "2"}).Error; err != nil {
		t.Fatal(err)
	}
	oldMode, oldEnabledDB := config.ApplicationConfig.Mode, config.LoggerConfig.EnabledDB
	config.ApplicationConfig.Mode, config.LoggerConfig.EnabledDB = "dev", false
	t.Cleanup(func() { config.ApplicationConfig.Mode, config.LoggerConfig.EnabledDB = oldMode, oldEnabledDB })

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(
		`{"username":"audit-admin","password":"audit-test-password","code":"x","uuid":"x"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("db", db)
	if _, err := handler.Authenticator(c); err != nil {
		t.Fatalf("内部登录失败：%v", err)
	}

	var logs []models.AuditLog
	if err := db.Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("login 审计行数 = %d, want 1", len(logs))
	}
	row := logs[0]
	if row.Event != EventLogin || row.UserId != 42 || row.ObjectType != "user" || row.ObjectId != 42 {
		t.Errorf("登录审计定位字段 = %+v", row)
	}
	if row.OldValue != "null" || row.NewValue != "null" {
		t.Errorf("登录审计 old/new = %q/%q, want null/null", row.OldValue, row.NewValue)
	}
}
