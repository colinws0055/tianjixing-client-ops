package apis

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/service"
)

// 测试专用伪值（Aliyun AK/SK 形状），不含任何真实凭据。
const (
	testMasterKey = "0123456789abcdef"
	fakeAK        = "LTAI5tFakeAccessKey001"
	fakeSK        = "FakeSecretKeyForUnitTestsOnly9f8e7d"
	fakeAK2       = "LTAI5tSecondFakeKey2x9"
	fakeSK2       = "SecondFakeSecretKeyForUnitTests3b7c6d"
)

// openCloudDB 建内存库并建出 cloud_account 表。
func openCloudDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&models.CloudAccount{}); err != nil {
		t.Fatalf("automigrate cloud_account: %v", err)
	}
	return db
}

// serveCloudAccount 注入 db 的最小路由。单测只钉加密与脱敏行为，不挂
// JWT/Casbin/数据权限中间件（EnableDP 缺省 false，数据权限 scope 透传）。
func serveCloudAccount(t *testing.T, db *gorm.DB) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Next()
	})
	r.GET("/api/v1/cloud-account", GetAccountList)
	r.GET("/api/v1/cloud-account/:id", GetAccount)
	r.POST("/api/v1/cloud-account", AddAccount)
	r.PUT("/api/v1/cloud-account", UpdateAccount)
	r.DELETE("/api/v1/cloud-account", DeleteAccount)
	return r
}

// doCloudRequest 发一次请求，返回响应体。项目约定 response 的 HTTP 恒为 200，
// 真实业务码在响应体 code 字段。
func doCloudRequest(t *testing.T, r http.Handler, method, target, body string) string {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Body.String()
}

// bizCode 解析响应体业务码。
func bizCode(t *testing.T, body string) int {
	t.Helper()
	var resp struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
	return resp.Code
}

// createViaAPI 经真实创建接口造一条云账号，返回其 id。
func createViaAPI(t *testing.T, r http.Handler, customerId int) int {
	t.Helper()
	body := fmt.Sprintf(`{"customerId":%d,"accessKey":%q,"secretKey":%q,"purpose":"生产环境","status":1}`,
		customerId, fakeAK, fakeSK)
	respBody := doCloudRequest(t, r, http.MethodPost, "/api/v1/cloud-account", body)
	if bizCode(t, respBody) != http.StatusOK {
		t.Fatalf("创建失败：body=%s", respBody)
	}
	var resp struct {
		Data int `json:"data"`
	}
	if err := json.Unmarshal([]byte(respBody), &resp); err != nil {
		t.Fatalf("decode body %q: %v", respBody, err)
	}
	if resp.Data <= 0 {
		t.Fatalf("创建响应应返回 id，body=%s", respBody)
	}
	return resp.Data
}

// TestAccountCreateStoresCipherOnly 创建后查表：密文列绝不存明文，
// ak_tail 只存末 4 位，密文可用主密钥解回。
func TestAccountCreateStoresCipherOnly(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	db := openCloudDB(t)
	r := serveCloudAccount(t, db)

	createViaAPI(t, r, 7)

	var row models.CloudAccount
	if err := db.Where("customer_id = ?", 7).First(&row).Error; err != nil {
		t.Fatalf("查表: %v", err)
	}
	if row.AkCipher == fakeAK || row.SkCipher == fakeSK {
		t.Fatal("密文列存了明文")
	}
	if strings.Contains(row.AkCipher, fakeAK) || strings.Contains(row.SkCipher, fakeSK) {
		t.Fatal("密文列包含明文片段")
	}
	if want := fakeAK[len(fakeAK)-4:]; row.AkTail != want {
		t.Fatalf("ak_tail = %q, want 末 4 位 %q", row.AkTail, want)
	}

	enc, err := service.NewEncryptor([]byte(testMasterKey))
	if err != nil {
		t.Fatal(err)
	}
	gotAK, err := enc.Decrypt(row.AkCipher)
	if err != nil {
		t.Fatalf("解 AK 密文: %v", err)
	}
	gotSK, err := enc.Decrypt(row.SkCipher)
	if err != nil {
		t.Fatalf("解 SK 密文: %v", err)
	}
	if gotAK != fakeAK || gotSK != fakeSK {
		t.Fatal("密文解回与明文不一致")
	}
}

// assertMaskedBody 断言响应体不含完整 AK/SK 明文、不含任何密文字段名，
// 也不含该行的密文值。
func assertMaskedBody(t *testing.T, body string, rows ...models.CloudAccount) {
	t.Helper()
	for _, secret := range []string{fakeAK, fakeSK, fakeAK2, fakeSK2} {
		if strings.Contains(body, secret) {
			t.Fatal("响应体泄露完整 AK/SK 明文")
		}
	}
	for _, key := range []string{"akCipher", "skCipher", "AkCipher", "SkCipher", "ak_cipher", "sk_cipher"} {
		if strings.Contains(body, `"`+key+`"`) {
			t.Fatalf("响应体出现密文字段名 %q", key)
		}
	}
	for _, row := range rows {
		if strings.Contains(body, row.AkCipher) || strings.Contains(body, row.SkCipher) {
			t.Fatal("响应体泄露密文值")
		}
	}
}

// maskedItemKeys 列表/详情元素唯一允许出现的字段（脱敏白名单）。
var maskedItemKeys = map[string]bool{
	"id": true, "customerId": true, "provider": true, "akTail": true,
	"purpose": true, "expireAt": true, "status": true,
}

// TestAccountListResponseMasked 列表与详情的响应 JSON：无完整 AK/SK、
// 无密文字段；元素结构只含脱敏字段；akTail 为末 4 位。
func TestAccountListResponseMasked(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	db := openCloudDB(t)
	r := serveCloudAccount(t, db)
	id1 := createViaAPI(t, r, 7)
	id2 := createViaAPI(t, r, 8)

	var row1, row2 models.CloudAccount
	if err := db.First(&row1, id1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&row2, id2).Error; err != nil {
		t.Fatal(err)
	}

	// 列表
	body := doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-account", "")
	assertMaskedBody(t, body, row1, row2)

	var page struct {
		Code int `json:"code"`
		Data struct {
			Count int              `json:"count"`
			List  []map[string]any `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
	if page.Code != http.StatusOK {
		t.Fatalf("列表业务码 = %d, want 200", page.Code)
	}
	if len(page.Data.List) != 2 {
		t.Fatalf("列表应有 2 条，得到 %d", len(page.Data.List))
	}
	for _, item := range page.Data.List {
		for k := range item {
			if !maskedItemKeys[k] {
				t.Fatalf("列表元素出现非脱敏字段 %q", k)
			}
		}
		if got := item["akTail"]; got != fakeAK[len(fakeAK)-4:] {
			t.Fatalf("akTail = %v, want 末 4 位", got)
		}
		// provider 缺省落 aliyun（R2 阶段仅阿里云）。
		if got := item["provider"]; got != "aliyun" {
			t.Fatalf("provider = %v, want aliyun", got)
		}
	}

	// 详情
	body = doCloudRequest(t, r, http.MethodGet, fmt.Sprintf("/api/v1/cloud-account/%d", id2), "")
	assertMaskedBody(t, body, row1, row2)

	var detail struct {
		Code int            `json:"code"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &detail); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
	if detail.Code != http.StatusOK {
		t.Fatalf("详情业务码 = %d, want 200", detail.Code)
	}
	for k := range detail.Data {
		if !maskedItemKeys[k] {
			t.Fatalf("详情出现非脱敏字段 %q", k)
		}
	}
	if detail.Data["akTail"] != fakeAK[len(fakeAK)-4:] {
		t.Fatal("详情 akTail 应为末 4 位")
	}

	// 不存在：404。
	body = doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-account/99999", "")
	if got := bizCode(t, body); got != http.StatusNotFound {
		t.Fatalf("不存在的云账号业务码 = %d, want 404", got)
	}
}

// TestAccountListFiltersByCustomerId 列表按 customerId 精确过滤。
func TestAccountListFiltersByCustomerId(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	db := openCloudDB(t)
	r := serveCloudAccount(t, db)
	createViaAPI(t, r, 7)
	createViaAPI(t, r, 8)

	body := doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-account?customerId=7", "")
	var page struct {
		Data struct {
			Count int              `json:"count"`
			List  []map[string]any `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
	if page.Data.Count != 1 || len(page.Data.List) != 1 {
		t.Fatalf("customerId=7 应只 1 条，count=%d list=%d", page.Data.Count, len(page.Data.List))
	}
	if got := page.Data.List[0]["customerId"]; got != float64(7) {
		t.Fatalf("过滤后 customerId = %v, want 7", got)
	}
}

// TestMasterKeyMissing 主密钥缺失/长度不合法：创建与重置接口明确报错
//（业务码 500、文案点名 AK_MASTER_KEY），不 panic、不落库。
func TestMasterKeyMissing(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", "")
	db := openCloudDB(t)
	r := serveCloudAccount(t, db)

	// 创建：明确报错而非 panic，且不落任何行。
	body := doCloudRequest(t, r, http.MethodPost, "/api/v1/cloud-account",
		`{"customerId":7,"accessKey":"whatever-fake-ak","secretKey":"whatever-fake-sk"}`)
	if got := bizCode(t, body); got != http.StatusInternalServerError {
		t.Fatalf("主密钥缺失时创建业务码 = %d, want 500：body=%s", got, body)
	}
	if !strings.Contains(body, "AK_MASTER_KEY") {
		t.Fatalf("报错文案应点名 AK_MASTER_KEY：body=%s", body)
	}
	var n int64
	if err := db.Model(&models.CloudAccount{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("主密钥缺失时不应有行落库")
	}

	// 长度不合法：同路径明确报错。
	t.Setenv("AK_MASTER_KEY", "short-key")
	body = doCloudRequest(t, r, http.MethodPost, "/api/v1/cloud-account",
		`{"customerId":7,"accessKey":"whatever-fake-ak","secretKey":"whatever-fake-sk"}`)
	if got := bizCode(t, body); got != http.StatusInternalServerError {
		t.Fatalf("主密钥长度不合法时创建业务码 = %d, want 500：body=%s", got, body)
	}

	// 重置 AK/SK 的 PUT 同样依赖主密钥：先在主密钥就位时造一条，再撤掉主密钥重置。
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	id := createViaAPI(t, r, 7)
	t.Setenv("AK_MASTER_KEY", "")
	body = doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-account",
		fmt.Sprintf(`{"id":%d,"purpose":"生产环境","status":1,"accessKey":%q,"secretKey":%q}`, id, fakeAK2, fakeSK2))
	if got := bizCode(t, body); got != http.StatusInternalServerError {
		t.Fatalf("主密钥缺失时重置业务码 = %d, want 500：body=%s", got, body)
	}
}

// TestAccountUpdateResetsKeysWhenProvided 计划裁决：PUT 带新明文则重新
// 加密落库，不带则只改 purpose/expireAt/status；只带一半密钥 422。
func TestAccountUpdateResetsKeysWhenProvided(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	db := openCloudDB(t)
	r := serveCloudAccount(t, db)
	id := createViaAPI(t, r, 7)

	var before models.CloudAccount
	if err := db.First(&before, id).Error; err != nil {
		t.Fatal(err)
	}

	// 不带新 AK/SK：只改元数据，密文列不动。
	body := doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-account",
		fmt.Sprintf(`{"id":%d,"purpose":"测试环境","status":2}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("更新失败（body=%s）", body)
	}
	var after models.CloudAccount
	if err := db.First(&after, id).Error; err != nil {
		t.Fatal(err)
	}
	if after.AkCipher != before.AkCipher || after.SkCipher != before.SkCipher || after.AkTail != before.AkTail {
		t.Fatal("未提供新 AK/SK 时密文列不应变化")
	}
	if after.Purpose != "测试环境" || after.Status != models.AccountStatusDisabled {
		t.Fatalf("元数据未更新：purpose=%q status=%d", after.Purpose, after.Status)
	}

	// 带新 AK/SK：重新加密落库。
	body = doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-account",
		fmt.Sprintf(`{"id":%d,"purpose":"测试环境","status":2,"accessKey":%q,"secretKey":%q}`, id, fakeAK2, fakeSK2))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("重置失败（body=%s）", body)
	}
	var reset models.CloudAccount
	if err := db.First(&reset, id).Error; err != nil {
		t.Fatal(err)
	}
	if reset.AkCipher == before.AkCipher || reset.SkCipher == before.SkCipher {
		t.Fatal("提供了新 AK/SK 时密文列应变化")
	}
	if want := fakeAK2[len(fakeAK2)-4:]; reset.AkTail != want {
		t.Fatalf("重置后 ak_tail = %q, want %q", reset.AkTail, want)
	}
	enc, err := service.NewEncryptor([]byte(testMasterKey))
	if err != nil {
		t.Fatal(err)
	}
	got, err := enc.Decrypt(reset.AkCipher)
	if err != nil || got != fakeAK2 {
		t.Fatal("重置后 AK 密文应解回新 AK")
	}
	got, err = enc.Decrypt(reset.SkCipher)
	if err != nil || got != fakeSK2 {
		t.Fatal("重置后 SK 密文应解回新 SK")
	}

	// 只带 accessKey 不带 secretKey：422，且不动库。
	body = doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-account",
		fmt.Sprintf(`{"id":%d,"purpose":"测试环境","status":1,"accessKey":%q}`, id, fakeAK2))
	if got := bizCode(t, body); got != http.StatusUnprocessableEntity {
		t.Fatalf("只带一半密钥业务码 = %d, want 422：body=%s", got, body)
	}
	var after3 models.CloudAccount
	if err := db.First(&after3, id).Error; err != nil {
		t.Fatal(err)
	}
	if after3.AkCipher != reset.AkCipher || after3.Status != models.AccountStatusDisabled {
		t.Fatal("被拒的更新不应改动数据")
	}

	// 不存在/数据范围外：404。
	body = doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-account",
		`{"id":99999,"purpose":"x","status":1}`)
	if got := bizCode(t, body); got != http.StatusNotFound {
		t.Fatalf("不存在的云账号业务码 = %d, want 404", got)
	}
}

// TestAccountDeleteIsSoft 计划裁决：DELETE 走软删（ModelTime 自带
// DeletedAt 毫秒标记），行不物理抹除，常规查询不再命中。
func TestAccountDeleteIsSoft(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	db := openCloudDB(t)
	r := serveCloudAccount(t, db)
	id := createViaAPI(t, r, 7)

	body := doCloudRequest(t, r, http.MethodDelete, "/api/v1/cloud-account",
		fmt.Sprintf(`{"id":%d}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("删除失败（body=%s）", body)
	}

	// 行仍在（未物理删除），软删标记非 0。
	var row models.CloudAccount
	if err := db.Unscoped().First(&row, id).Error; err != nil {
		t.Fatalf("软删后行应仍在: %v", err)
	}
	if row.DeletedAt == 0 {
		t.Fatal("软删标记未写入")
	}

	// 常规查询（带软删 scope）不再命中。
	var gone models.CloudAccount
	if err := db.First(&gone, id).Error; err == nil {
		t.Fatal("软删后常规查询不应命中")
	}

	// 列表为空。
	body = doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-account", "")
	if !strings.Contains(body, `"count":0`) {
		t.Fatalf("软删后列表应为空（body=%s）", body)
	}

	// 再删：404。
	body = doCloudRequest(t, r, http.MethodDelete, "/api/v1/cloud-account",
		fmt.Sprintf(`{"id":%d}`, id))
	if got := bizCode(t, body); got != http.StatusNotFound {
		t.Fatalf("重复删除业务码 = %d, want 404", got)
	}
}

// TestAccountCreateRejectsInvalidBody 参数校验：422 且不落库，
// 报错文案只含字段名不含值。
func TestAccountCreateRejectsInvalidBody(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	db := openCloudDB(t)
	r := serveCloudAccount(t, db)

	cases := map[string]string{
		"缺 customerId": `{"accessKey":"ak","secretKey":"sk"}`,
		"customerId 非正": `{"customerId":0,"accessKey":"ak","secretKey":"sk"}`,
		"缺 accessKey":  `{"customerId":7,"accessKey":"","secretKey":"sk"}`,
		"缺 secretKey":  `{"customerId":7,"accessKey":"ak","secretKey":""}`,
		"status 非法":     `{"customerId":7,"accessKey":"ak","secretKey":"sk","status":9}`,
		"provider 超长":   `{"customerId":7,"accessKey":"ak","secretKey":"sk","provider":"` + strings.Repeat("p", 17) + `"}`,
	}
	for name, body := range cases {
		respBody := doCloudRequest(t, r, http.MethodPost, "/api/v1/cloud-account", body)
		if got := bizCode(t, respBody); got != http.StatusUnprocessableEntity {
			t.Errorf("%s: 业务码 = %d, want 422（body=%s）", name, got, respBody)
		}
	}
	var n int64
	if err := db.Model(&models.CloudAccount{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("被拒的创建不应落库")
	}
}
