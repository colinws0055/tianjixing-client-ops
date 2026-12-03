// F11 客户端云资源费用接口（R2-8）的 HTTP 层测试：经生产挂载
// client.MountRoutes 走完整链路（客户端 JWT 验签 → handler → 请求库注入，
// 测试基建复用 project_test.go）。本文件的核心是成本保密红线钉子
//（PRD §5）：响应行键集恰为白名单，成本/差价/凭据字样在响应任何
// 位置出现即失败。

package apis_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/client/apis"
	cloudmodels "tianjixing/client-ops/app/cloud/models"
)

// clientResourceItemKeys 客户端资源费用行唯一允许出现的字段（接口契约
// 逐字）：键集断言是双向的——多一个键（costPrice/margin 等成本、差价或
// 内部管理字段泄漏）或少一个键都失败。
var clientResourceItemKeys = map[string]bool{
	"resourceId": true,
	"name":       true,
	"type":       true,
	"expireAt":   true,
	"salePrice":  true,
}

// redlineBannedSubstrings 响应原文任何位置都不允许出现的红线字样：成本、
// 差价与云账号凭据字段的 camel/snake 两种写法（PRD §5）。键集白名单之外
// 的原文级第二道防线——将来有人往响应顶层塞键也拦得住。
var redlineBannedSubstrings = []string{
	"costPrice", "cost_price", "margin", "akCipher", "skCipher",
}

// openClientCloudDB 建出归属链全链的内存库：cloud_account / cloud_resource
//（归属链 claims.CustomerID → cloud_account → cloud_resource，不回查
// customer 表，与 projects 接口同口径）。
func openClientCloudDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&cloudmodels.CloudAccount{}, &cloudmodels.CloudResource{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// cloudFixture 归属链布点：A 名下启用/停用/软删三个云账号，启用账号下
// 三个资源（其中一个软删）另两个不可见账号下各一资源；B 名下一个启用
// 账号一资源。资源按创建顺序取 id（A 可见两行 id 最小，列表按 id 升序断言）。
type cloudFixture struct {
	acctA          cloudmodels.CloudAccount  // A 启用
	acctADisabled  cloudmodels.CloudAccount  // A 停用（status=2）
	acctADeleted   cloudmodels.CloudAccount  // A 软删
	acctB          cloudmodels.CloudAccount  // B 启用
	resAExp        cloudmodels.CloudResource // A 可见：有到期日
	resANoExp      cloudmodels.CloudResource // A 可见：无到期日（expireAt=null）
	resADisabledAc cloudmodels.CloudResource // 不可见：所属账号停用
	resADeletedAc  cloudmodels.CloudResource // 不可见：所属账号软删
	resADeleted    cloudmodels.CloudResource // 不可见：资源本身软删
	resB           cloudmodels.CloudResource // B 可见
}

// seedCloudFixture 播种上述布点：先建四个账号，再按可见顺序建六个资源
//（A 可见的两行最先创建），最后软删「软删账号」与「软删资源」。
func seedCloudFixture(t *testing.T, db *gorm.DB) cloudFixture {
	t.Helper()
	fx := cloudFixture{}
	fx.acctA = cloudmodels.CloudAccount{CustomerId: customerAId, Provider: "aliyun", AkTail: "a1b2", Purpose: "资源与费用监控", Status: cloudmodels.AccountStatusEnabled}
	fx.acctADisabled = cloudmodels.CloudAccount{CustomerId: customerAId, Provider: "aliyun", AkTail: "c3d4", Purpose: "资源与费用监控", Status: cloudmodels.AccountStatusDisabled}
	fx.acctADeleted = cloudmodels.CloudAccount{CustomerId: customerAId, Provider: "aliyun", AkTail: "e5f6", Purpose: "资源与费用监控", Status: cloudmodels.AccountStatusEnabled}
	fx.acctB = cloudmodels.CloudAccount{CustomerId: customerBId, Provider: "aliyun", AkTail: "0a9b", Purpose: "资源与费用监控", Status: cloudmodels.AccountStatusEnabled}
	for _, acc := range []*cloudmodels.CloudAccount{&fx.acctA, &fx.acctADisabled, &fx.acctADeleted, &fx.acctB} {
		if err := db.Create(acc).Error; err != nil {
			t.Fatalf("seed cloud account: %v", err)
		}
	}
	expire := time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)
	fx.resAExp = cloudmodels.CloudResource{AccountId: fx.acctA.Id, Provider: "aliyun", Type: "ecs", InstanceId: "i-a1", Name: "甲公司官网服务器", Region: "cn-hangzhou", Spec: "2C4G", ExpireAt: &expire, CostPrice: 100, SalePrice: 150}
	fx.resANoExp = cloudmodels.CloudResource{AccountId: fx.acctA.Id, Provider: "aliyun", Type: "oss", InstanceId: "o-a2", Name: "甲公司存储桶", Region: "cn-hangzhou", Spec: "标准存储", CostPrice: 60, SalePrice: 0}
	fx.resADisabledAc = cloudmodels.CloudResource{AccountId: fx.acctADisabled.Id, Provider: "aliyun", Type: "domain", InstanceId: "d-a3", Name: "停用账号下域名", CostPrice: 10, SalePrice: 20}
	fx.resADeletedAc = cloudmodels.CloudResource{AccountId: fx.acctADeleted.Id, Provider: "aliyun", Type: "domain", InstanceId: "d-a4", Name: "软删账号下域名", CostPrice: 10, SalePrice: 20}
	fx.resADeleted = cloudmodels.CloudResource{AccountId: fx.acctA.Id, Provider: "aliyun", Type: "cert", InstanceId: "c-a5", Name: "软删证书", CostPrice: 0, SalePrice: 30}
	fx.resB = cloudmodels.CloudResource{AccountId: fx.acctB.Id, Provider: "aliyun", Type: "ecs", InstanceId: "i-b1", Name: "乙公司服务器", Region: "cn-shanghai", Spec: "2C8G", CostPrice: 30, SalePrice: 45}
	for _, res := range []*cloudmodels.CloudResource{&fx.resAExp, &fx.resANoExp, &fx.resADisabledAc, &fx.resADeletedAc, &fx.resADeleted, &fx.resB} {
		if err := db.Create(res).Error; err != nil {
			t.Fatalf("seed cloud resource: %v", err)
		}
	}
	// 软删各一行（ModelTime 毫秒标记，db.Delete 触发软删而非物理删）。
	if err := db.Delete(&fx.resADeleted).Error; err != nil {
		t.Fatalf("软删资源: %v", err)
	}
	if err := db.Delete(&fx.acctADeleted).Error; err != nil {
		t.Fatalf("软删账号: %v", err)
	}
	return fx
}

// 钉子：新路由在客户端 JWT 中间件之后，无 token 一律 401。
func TestClientCloudResourcesRequireClientJWT(t *testing.T) {
	db := openClientCloudDB(t)
	r := newClientProjectEngine(t, db)
	rec := doClient(r, http.MethodGet, "/api/client/cloud-resources", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("HTTP = %d, want 401（body=%s）", rec.Code, rec.Body.String())
	}
}

// 钉子：客户只见自己客户主体名下、启用账号下的资源——停用账号、软删
// 账号、软删资源的行一律不可见；A/B 两方向各自隔离。回执形状为
// {code:200, list:[{resourceId, name, type, expireAt, salePrice}]}，
// expireAt 为可空字符串（无到期日为 null），salePrice 为我方售价。
func TestClientCloudResourcesListOnlyOwnEnabled(t *testing.T) {
	db := openClientCloudDB(t)
	fx := seedCloudFixture(t, db)
	r := newClientProjectEngine(t, db)

	rec := doClient(r, http.MethodGet, "/api/client/cloud-resources", clientToken(t, contactAId, customerAId))
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	list, ok := body["list"].([]any)
	if !ok || len(list) != 2 {
		t.Fatalf("list = %v, want 恰 2 行（名下资源隔离被打破？）", body["list"])
	}
	// 第一行：有到期日的资源，五个契约字段全对（id 升序在最先）。
	row0, ok := list[0].(map[string]any)
	if !ok {
		t.Fatalf("list[0] 不是对象: %v", list[0])
	}
	if row0["resourceId"] != float64(fx.resAExp.Id) || row0["name"] != fx.resAExp.Name ||
		row0["type"] != fx.resAExp.Type || row0["salePrice"] != float64(fx.resAExp.SalePrice) {
		t.Fatalf("第一行 = %v, want 资源 %d 的契约字段", row0, fx.resAExp.Id)
	}
	gotExp, ok := row0["expireAt"].(string)
	if !ok {
		t.Fatalf("expireAt 应为字符串: %v", row0["expireAt"])
	}
	parsed, err := time.Parse(time.RFC3339, gotExp)
	if err != nil || parsed.Unix() != fx.resAExp.ExpireAt.Unix() {
		t.Fatalf("expireAt = %q（err=%v）, want 种子到期时刻 %v", gotExp, err, fx.resAExp.ExpireAt)
	}
	// 第二行：无到期日的资源 expireAt 为 null，未设置售价按 0 下发。
	row1, ok := list[1].(map[string]any)
	if !ok {
		t.Fatalf("list[1] 不是对象: %v", list[1])
	}
	if row1["resourceId"] != float64(fx.resANoExp.Id) {
		t.Fatalf("第二行 = %v, want 资源 %d", row1, fx.resANoExp.Id)
	}
	if v, has := row1["expireAt"]; !has || v != nil {
		t.Fatalf("无到期日资源的 expireAt 应为 null: %v", row1["expireAt"])
	}
	if row1["salePrice"] != float64(fx.resANoExp.SalePrice) {
		t.Fatalf("salePrice = %v, want %v（未设置售价按 0 下发）", row1["salePrice"], fx.resANoExp.SalePrice)
	}

	// B 同理恰见自己的 1 行（A 的资源对 B 不可见，隔离双向成立）。
	rec = doClient(r, http.MethodGet, "/api/client/cloud-resources", clientToken(t, contactBId, customerBId))
	if rec.Code != http.StatusOK {
		t.Fatalf("B: HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	body = decodeClientBody(t, rec)
	list, ok = body["list"].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("B 的 list = %v, want 恰 1 行", body["list"])
	}
	if row, _ := list[0].(map[string]any); row == nil || row["resourceId"] != float64(fx.resB.Id) {
		t.Fatalf("B 的 list 行 = %v, want 资源 %d", list[0], fx.resB.Id)
	}
}

// 红线钉子（审查重点 #1）：响应行的键集恰为白名单——双向相等，多一个
// 键（成本/差价/凭据或内部管理字段泄漏）或少一个键都失败；响应原文
// 任何位置不得出现红线字样。
func TestClientCloudResourcesResponseKeySetIsRedlineWhitelist(t *testing.T) {
	db := openClientCloudDB(t)
	seedCloudFixture(t, db)
	r := newClientProjectEngine(t, db)

	rec := doClient(r, http.MethodGet, "/api/client/cloud-resources", clientToken(t, contactAId, customerAId))
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	list, ok := body["list"].([]any)
	if !ok || len(list) != 2 {
		t.Fatalf("list = %v, want 2 行", body["list"])
	}
	for i, raw := range list {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("list[%d] 不是对象: %v", i, raw)
		}
		if len(row) != len(clientResourceItemKeys) {
			t.Fatalf("list[%d] 有 %d 个键（row=%v）, want 恰 %d 个（白名单=%v）",
				i, len(row), row, len(clientResourceItemKeys), clientResourceItemKeys)
		}
		for k := range row {
			if !clientResourceItemKeys[k] {
				t.Fatalf("list[%d] 出现白名单外的键 %q（成本/差价/内部字段泄漏？row=%v）", i, k, row)
			}
		}
		for k := range clientResourceItemKeys {
			if _, ok := row[k]; !ok {
				t.Fatalf("list[%d] 缺少契约键 %q（row=%v）", i, k, row)
			}
		}
	}
	for _, banned := range redlineBannedSubstrings {
		if strings.Contains(rec.Body.String(), banned) {
			t.Fatalf("响应原文出现红线字样 %q（body=%s）", banned, rec.Body.String())
		}
	}
}

// 钉子：DTO 本体 marshal 出的键集恰为白名单——「类型定义即约束」的
// 行为化：ClientResourceItem 里不存在成本字段的对应键，运行时行为与
// 编译期形状互相印证（与 HTTP 级键集断言互为双保险）。
func TestClientResourceItemMarshalsExactlyWhitelist(t *testing.T) {
	expire := "2030-05-01T12:00:00Z"
	b, err := json.Marshal(apis.ClientResourceItem{
		ResourceId: 1,
		Name:       "甲公司官网服务器",
		Type:       "ecs",
		ExpireAt:   &expire,
		SalePrice:  150,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var row map[string]any
	if err := json.Unmarshal(b, &row); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}
	if len(row) != len(clientResourceItemKeys) {
		t.Fatalf("DTO 键数 = %d（row=%v）, want 恰 %d 个（白名单=%v）",
			len(row), row, len(clientResourceItemKeys), clientResourceItemKeys)
	}
	for k := range row {
		if !clientResourceItemKeys[k] {
			t.Fatalf("DTO 出现白名单外的键 %q（成本字段被加进 DTO？row=%v）", k, row)
		}
	}
	for k := range clientResourceItemKeys {
		if _, ok := row[k]; !ok {
			t.Fatalf("DTO 缺少契约键 %q（row=%v）", k, row)
		}
	}
}
