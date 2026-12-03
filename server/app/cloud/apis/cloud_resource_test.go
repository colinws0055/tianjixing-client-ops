package apis

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	adminmodels "tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/app/cloud/models"
)

// openResourceDB 建内存库并建出 cloud_account + cloud_resource 两表
//（customerId 过滤需经 cloud_account 联表，两表都得在）。
func openResourceDB(t *testing.T) *gorm.DB {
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
	if err := db.AutoMigrate(&models.CloudAccount{}, &models.CloudResource{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// serveCloudResource 注入 db 的最小路由（同 serveCloudAccount：不挂
// JWT/Casbin/数据权限中间件，EnableDP 缺省 false，数据权限 scope 透传）。
func serveCloudResource(t *testing.T, db *gorm.DB) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Next()
	})
	r.GET("/api/v1/cloud-resource", GetResourceList)
	r.PUT("/api/v1/cloud-resource/price", SetResourcePrice)
	return r
}

// seedAccount 直接落一行云账号：列表/售价测试只关心归属关系，不走加密路径。
func seedAccount(t *testing.T, db *gorm.DB, customerId int) int {
	t.Helper()
	row := models.CloudAccount{CustomerId: customerId}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row.Id
}

// seedResource 直接落一行云资源（seq 只用于造唯一的 instanceId），返回其 id。
func seedResource(t *testing.T, db *gorm.DB, accountId, seq int, typ string, cost, sale float64) int {
	t.Helper()
	row := models.CloudResource{
		AccountId:  accountId,
		Provider:   "aliyun",
		Type:       typ,
		InstanceId: fmt.Sprintf("i-%s-%02d", typ, seq),
		Name:       "测试资源",
		Region:     "cn-hangzhou",
		Spec:       "2C4G",
		CostPrice:  cost,
		SalePrice:  sale,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row.Id
}

// resourceItemKeys 列表/售价设置响应元素唯一允许出现的字段（内部 DTO 白名单）。
var resourceItemKeys = map[string]bool{
	"id": true, "accountId": true, "provider": true, "type": true,
	"instanceId": true, "name": true, "region": true, "spec": true,
	"expireAt": true, "costPrice": true, "salePrice": true, "margin": true,
	"deepLink": true,
}

// decodeResourcePage 解出业务码与分页数据。
func decodeResourcePage(t *testing.T, body string) (int, int, []map[string]any) {
	t.Helper()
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
	return page.Code, page.Data.Count, page.Data.List
}

// TestResourceListContainsDualPrices 列表 DTO 含成本/售价/差价，
// margin = salePrice - costPrice；元素字段集恰为内部 DTO 白名单。
func TestResourceListContainsDualPrices(t *testing.T) {
	db := openResourceDB(t)
	r := serveCloudResource(t, db)
	acct := seedAccount(t, db, 7)
	seedResource(t, db, acct, 1, "ecs", 100, 0)
	seedResource(t, db, acct, 2, "domain", 60, 80)

	body := doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-resource", "")
	code, count, list := decodeResourcePage(t, body)
	if code != http.StatusOK || count != 2 || len(list) != 2 {
		t.Fatalf("列表业务码/数量不符：code=%d count=%d list=%d（body=%s）", code, count, len(list), body)
	}
	byType := map[string]map[string]any{}
	for _, item := range list {
		for k := range item {
			if !resourceItemKeys[k] {
				t.Fatalf("列表元素出现非白名单字段 %q", k)
			}
		}
		byType[item["type"].(string)] = item
	}
	if got := byType["ecs"]["costPrice"]; got != float64(100) {
		t.Fatalf("ecs costPrice = %v, want 100", got)
	}
	if got := byType["ecs"]["salePrice"]; got != float64(0) {
		t.Fatalf("ecs salePrice = %v, want 0（未设置）", got)
	}
	// 未设售价的资源差价为 -成本价。
	if got := byType["ecs"]["margin"]; got != float64(-100) {
		t.Fatalf("ecs margin = %v, want -100", got)
	}
	if got := byType["domain"]["salePrice"]; got != float64(80) {
		t.Fatalf("domain salePrice = %v, want 80", got)
	}
	if got := byType["domain"]["margin"]; got != float64(20) {
		t.Fatalf("domain margin = %v, want 20（80-60）", got)
	}
}

// TestResourceListFiltersByTypeAndCustomer type 直过滤资源表；
// customerId 经 cloud_account 联表过滤（资源表只有 account_id）。
func TestResourceListFiltersByTypeAndCustomer(t *testing.T) {
	db := openResourceDB(t)
	r := serveCloudResource(t, db)
	a7 := seedAccount(t, db, 7)
	a8 := seedAccount(t, db, 8)
	seedResource(t, db, a7, 1, "ecs", 100, 0)
	seedResource(t, db, a7, 2, "domain", 60, 0)
	seedResource(t, db, a8, 3, "ecs", 30, 0)

	cases := []struct {
		query string
		want  int
	}{
		{"", 3},
		{"?type=ecs", 2},
		{"?type=domain", 1},
		{"?customerId=7", 2},
		{"?customerId=8", 1},
		{"?type=ecs&customerId=7", 1},
		{"?type=domain&customerId=8", 0},
	}
	for _, tc := range cases {
		body := doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-resource"+tc.query, "")
		code, count, _ := decodeResourcePage(t, body)
		if code != http.StatusOK {
			t.Errorf("%s: 业务码 = %d, want 200（body=%s）", tc.query, code, body)
			continue
		}
		if count != tc.want {
			t.Errorf("%s: count = %d, want %d（body=%s）", tc.query, count, tc.want, body)
		}
	}
}

// TestResourceListPaginates 分页：pageSize=2 时第 1 页 2 条、第 2 页 1 条，
// count 恒为总数。
func TestResourceListPaginates(t *testing.T) {
	db := openResourceDB(t)
	r := serveCloudResource(t, db)
	acct := seedAccount(t, db, 7)
	for i := 1; i <= 3; i++ {
		seedResource(t, db, acct, i, "ecs", float64(i)*10, 0)
	}

	body := doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-resource?pageIndex=1&pageSize=2", "")
	code, count, list := decodeResourcePage(t, body)
	if code != http.StatusOK || count != 3 || len(list) != 2 {
		t.Fatalf("第 1 页：code=%d count=%d list=%d（body=%s）", code, count, len(list), body)
	}
	body = doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-resource?pageIndex=2&pageSize=2", "")
	code, count, list = decodeResourcePage(t, body)
	if code != http.StatusOK || count != 3 || len(list) != 1 {
		t.Fatalf("第 2 页：code=%d count=%d list=%d（body=%s）", code, count, len(list), body)
	}
}

// TestResourceListContainsDeepLink 列表 DTO 含 deepLink（F15 一键跳转）：
// 字典覆盖 ecs 的模板 → 链接用覆盖值并替换 {instanceId}；未覆盖的 oss
// 回落内置默认映射。字典类型名 cloud_deeplink 是迁移种子与服务层约定。
func TestResourceListContainsDeepLink(t *testing.T) {
	db := openResourceDB(t)
	if err := db.AutoMigrate(&adminmodels.SysDictData{}); err != nil {
		t.Fatalf("automigrate sys_dict_data: %v", err)
	}
	override := adminmodels.SysDictData{
		DictSort: 1, DictLabel: "ecs", DictValue: "https://custom.example.com/ecs/{instanceId}",
		DictType: "cloud_deeplink", Status: 1, IsDefault: "N", Default: "N",
	}
	if err := db.Create(&override).Error; err != nil {
		t.Fatal(err)
	}
	r := serveCloudResource(t, db)
	acct := seedAccount(t, db, 7)
	seedResource(t, db, acct, 1, "ecs", 100, 0)
	seedResource(t, db, acct, 2, "oss", 10, 0)

	body := doCloudRequest(t, r, http.MethodGet, "/api/v1/cloud-resource", "")
	code, count, list := decodeResourcePage(t, body)
	if code != http.StatusOK || count != 2 || len(list) != 2 {
		t.Fatalf("列表业务码/数量不符：code=%d count=%d list=%d（body=%s）", code, count, len(list), body)
	}
	byType := map[string]map[string]any{}
	for _, item := range list {
		byType[item["type"].(string)] = item
	}
	if got := byType["ecs"]["deepLink"]; got != "https://custom.example.com/ecs/i-ecs-01" {
		t.Fatalf("ecs deepLink = %v, want 字典覆盖值（body=%s）", got, body)
	}
	if got := byType["oss"]["deepLink"]; got != "https://oss.console.aliyun.com/bucket/i-oss-02/overview" {
		t.Fatalf("oss deepLink = %v, want 内置默认映射（body=%s）", got, body)
	}
}

// TestResourcePriceSetTakesEffect 售价设置生效：落库、响应返回更新行
//（差价按新售价算）；只改 sale_price 不动成本价；不存在 404。
func TestResourcePriceSetTakesEffect(t *testing.T) {
	db := openResourceDB(t)
	r := serveCloudResource(t, db)
	acct := seedAccount(t, db, 7)
	id := seedResource(t, db, acct, 1, "ecs", 100, 0)

	body := doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-resource/price",
		fmt.Sprintf(`{"resourceId":%d,"salePrice":88.5}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("设置售价业务码 = %d, want 200（body=%s）", got, body)
	}
	var resp struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
	for k := range resp.Data {
		if !resourceItemKeys[k] {
			t.Fatalf("响应出现非白名单字段 %q", k)
		}
	}
	if got := resp.Data["salePrice"]; got != float64(88.5) {
		t.Fatalf("响应 salePrice = %v, want 88.5", got)
	}
	if got := resp.Data["margin"]; got != float64(-11.5) {
		t.Fatalf("响应 margin = %v, want -11.5（88.5-100）", got)
	}

	var row models.CloudResource
	if err := db.First(&row, id).Error; err != nil {
		t.Fatal(err)
	}
	if row.SalePrice != 88.5 {
		t.Fatalf("落库 salePrice = %v, want 88.5", row.SalePrice)
	}
	if row.CostPrice != 100 {
		t.Fatal("售价设置不得改动成本价")
	}

	// 再改一次：新值生效、差价随之更新。
	body = doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-resource/price",
		fmt.Sprintf(`{"resourceId":%d,"salePrice":120}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("二次设置业务码 = %d, want 200（body=%s）", got, body)
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if got := resp.Data["margin"]; got != float64(20) {
		t.Fatalf("二次设置后 margin = %v, want 20（120-100）", got)
	}

	// 不存在/数据范围外：404。
	body = doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-resource/price",
		`{"resourceId":99999,"salePrice":1}`)
	if got := bizCode(t, body); got != http.StatusNotFound {
		t.Fatalf("不存在的资源业务码 = %d, want 404（body=%s）", got, body)
	}
}

// TestResourcePriceSetSameValueReturnsOK 同值设置售价仍返回 200 且
// updated_at 被刷新。MySQL 连接串未开 clientFoundRows，RowsAffected 按
// 「变化行」计数，同值设置全靠 GORM 对 Updates(map) 自动追加的
// updated_at=now（ModelTime.UpdatedAt 是约定 autoUpdateTime 字段）才不
// 误触 404 守卫。先把 updated_at 压到过去：追加生效则更新后必跳变到
// 当前，若有人改用 UpdateColumns（SkipHooks）或裸 SQL 绕过追加，
// updated_at 维持过去值——即便 SQLite 按匹配行计数仍回 200，
// 跳变断言也会先红。
func TestResourcePriceSetSameValueReturnsOK(t *testing.T) {
	db := openResourceDB(t)
	r := serveCloudResource(t, db)
	acct := seedAccount(t, db, 7)
	id := seedResource(t, db, acct, 1, "ecs", 100, 88.5)

	// 把 updated_at 压到过去（UpdateColumn 本身绕过 autoUpdateTime，恰作基线）。
	past := time.Now().Add(-time.Hour)
	if err := db.Model(&models.CloudResource{}).Where("id = ?", id).
		UpdateColumn("updated_at", past).Error; err != nil {
		t.Fatal(err)
	}

	body := doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-resource/price",
		fmt.Sprintf(`{"resourceId":%d,"salePrice":88.5}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("同值设置业务码 = %d, want 200（body=%s）", got, body)
	}

	var row models.CloudResource
	if err := db.First(&row, id).Error; err != nil {
		t.Fatal(err)
	}
	if row.SalePrice != 88.5 {
		t.Fatalf("salePrice = %v, want 88.5", row.SalePrice)
	}
	if !row.UpdatedAt.After(past) {
		t.Fatalf("updated_at 未从过去值跳变（现为 %v），autoUpdateTime 追加未生效", row.UpdatedAt)
	}
}

// TestResourcePriceSetRejectsInvalid 参数校验：负数售价、resourceId 非正、
// 缺 resourceId 均 422，且不落库。
func TestResourcePriceSetRejectsInvalid(t *testing.T) {
	db := openResourceDB(t)
	r := serveCloudResource(t, db)
	acct := seedAccount(t, db, 7)
	id := seedResource(t, db, acct, 1, "ecs", 100, 50)

	cases := map[string]string{
		"负数售价":       fmt.Sprintf(`{"resourceId":%d,"salePrice":-0.01}`, id),
		"salePrice 为负整数": fmt.Sprintf(`{"resourceId":%d,"salePrice":-1}`, id),
		"resourceId 非正":  `{"resourceId":0,"salePrice":10}`,
		"缺 resourceId":   `{"salePrice":10}`,
	}
	for name, body := range cases {
		respBody := doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-resource/price", body)
		if got := bizCode(t, respBody); got != http.StatusUnprocessableEntity {
			t.Errorf("%s: 业务码 = %d, want 422（body=%s）", name, got, respBody)
		}
	}
	var row models.CloudResource
	if err := db.First(&row, id).Error; err != nil {
		t.Fatal(err)
	}
	if row.SalePrice != 50 {
		t.Fatal("被拒的设置不应改动数据")
	}
}
