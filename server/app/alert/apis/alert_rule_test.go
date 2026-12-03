// 提醒规则更新接口（I3）的 HTTP 层测试：钉死「清空 webhook 落库」——
// 通用 Update 的 Updates(object) 会跳过零值字段，空串静默丢失。
package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/alert/models"
)

func openRuleAPIDB(t *testing.T) *gorm.DB {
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
	if err := db.AutoMigrate(&models.AlertRule{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// serveRuleUpdate 注入 db 与内部用户 identity 的最小路由（同 ticket
// comment 测试口径：不挂 JWT/Casbin/数据权限，EnableDP 缺省 false）。
func serveRuleUpdate(t *testing.T, db *gorm.DB, userId int) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(userId)})
		c.Next()
	})
	r.PUT("/api/v1/alert-rule", UpdateAlertRule)
	return r
}

func putRule(t *testing.T, r http.Handler, body string) (int, int) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alert-rule", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var resp struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode body %q: %v", w.Body.String(), err)
	}
	return w.Code, resp.Code
}

// 清空 webhook：传空串后回读必须为空串（I3 钉子）。
func TestRuleUpdateClearsWebhook(t *testing.T) {
	db := openRuleAPIDB(t)
	rule := models.AlertRule{Type: models.TypeResourceExpire, Days: "[1,7,30]", Webhook: "https://example.test/wecom", Status: models.RuleStatusEnabled}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	r := serveRuleUpdate(t, db, 7)

	httpCode, bizCode := putRule(t, r, `{"id":`+itoa(rule.Id)+`,"type":"resource_expire","days":"[1,7,30]","webhook":"","status":1}`)
	if httpCode != http.StatusOK || bizCode != http.StatusOK {
		t.Fatalf("清空 webhook HTTP=%d biz=%d, want 200/200", httpCode, bizCode)
	}
	var after models.AlertRule
	if err := db.First(&after, rule.Id).Error; err != nil {
		t.Fatal(err)
	}
	if after.Webhook != "" {
		t.Fatalf("清空后 webhook = %q, want 空串", after.Webhook)
	}
	if after.UpdateBy != 7 {
		t.Fatalf("update_by = %d, want 7", after.UpdateBy)
	}
}

// type 不可改：请求携带不同 type 被忽略，落库仍是原类型。
func TestRuleUpdateIgnoresTypeChange(t *testing.T) {
	db := openRuleAPIDB(t)
	rule := models.AlertRule{Type: models.TypeResourceExpire, Days: "[1,7,30]", Webhook: "", Status: models.RuleStatusEnabled}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	r := serveRuleUpdate(t, db, 7)

	// 请求 type 与行内不一致：校验用请求 type（ak_expire 合法），但落库
	// 绝不能改 type——否则唯一索引可被更新打穿。
	httpCode, bizCode := putRule(t, r, `{"id":`+itoa(rule.Id)+`,"type":"ak_expire","days":"[1,7]","webhook":"","status":1}`)
	if httpCode != http.StatusOK || bizCode != http.StatusOK {
		t.Fatalf("更新 HTTP=%d biz=%d, want 200/200", httpCode, bizCode)
	}
	var after models.AlertRule
	if err := db.First(&after, rule.Id).Error; err != nil {
		t.Fatal(err)
	}
	if after.Type != models.TypeResourceExpire {
		t.Fatalf("type 被改动为 %q, want 保持 resource_expire", after.Type)
	}
	if after.Days != "[1,7]" {
		t.Fatalf("days = %q, want [1,7]", after.Days)
	}
}

// 非法配置 422：webhook 前缀不合法。
func TestRuleUpdateRejectsInvalidWebhook(t *testing.T) {
	db := openRuleAPIDB(t)
	rule := models.AlertRule{Type: models.TypeResourceExpire, Days: "[1,7,30]", Webhook: "", Status: models.RuleStatusEnabled}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	r := serveRuleUpdate(t, db, 7)

	_, bizCode := putRule(t, r, `{"id":`+itoa(rule.Id)+`,"type":"resource_expire","days":"[1,7,30]","webhook":"ftp://example.com","status":1}`)
	if bizCode != http.StatusUnprocessableEntity {
		t.Fatalf("非法 webhook biz=%d, want 422", bizCode)
	}
	var after models.AlertRule
	if err := db.First(&after, rule.Id).Error; err != nil {
		t.Fatal(err)
	}
	if after.Days != "[1,7,30]" {
		t.Fatalf("被拒后 days 被改动: %q", after.Days)
	}
}

// update_by 单次写入（R4-0 移交项）：Updates 结构体值携带操作者一次落库，
// 断言落库值即可——末尾二次补写会造成双 SQL 路径与多余写放大。
func TestRuleUpdateWritesUpdateByInSingleStatement(t *testing.T) {
	db := openRuleAPIDB(t)
	rule := models.AlertRule{Type: models.TypeAkExpire, Days: "[1,7]", Webhook: "", Status: models.RuleStatusEnabled}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	r := serveRuleUpdate(t, db, 9)

	httpCode, bizCode := putRule(t, r, `{"id":`+itoa(rule.Id)+`,"type":"ak_expire","days":"[3,15]","webhook":"https://example.test/wecom","status":2}`)
	if httpCode != http.StatusOK || bizCode != http.StatusOK {
		t.Fatalf("更新 HTTP=%d biz=%d, want 200/200", httpCode, bizCode)
	}
	var after models.AlertRule
	if err := db.First(&after, rule.Id).Error; err != nil {
		t.Fatal(err)
	}
	if after.UpdateBy != 9 {
		t.Fatalf("update_by = %d, want 9（操作者应随 Updates 一次写入）", after.UpdateBy)
	}
	if after.Days != "[3,15]" || after.Webhook != "https://example.test/wecom" || after.Status != models.RuleStatusDisabled {
		t.Fatalf("更新后字段不符：%+v", after)
	}
}

func itoa(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}
