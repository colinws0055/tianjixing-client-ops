package service

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/cloud/models"
	"tianjixing/client-ops/app/cloud/provider"
)

// fakeSyncProvider 假 Provider（简报钉子）：不碰真实阿里云。记录每次
// ListResources 收到的凭据，供测试断言「停用账号不被调用」「解密失败的
// 账号被跳过且凭据是解密后的明文」。
type fakeSyncProvider struct {
	resources []provider.Resource
	calls     []provider.Credential
}

func (f *fakeSyncProvider) ListResources(ctx context.Context, cred provider.Credential) ([]provider.Resource, error) {
	f.calls = append(f.calls, cred)
	out := make([]provider.Resource, len(f.resources))
	copy(out, f.resources)
	return out, nil
}

func (f *fakeSyncProvider) GetBilling(ctx context.Context, cred provider.Credential, r provider.Resource) (float64, error) {
	return 42, nil
}

func (f *fakeSyncProvider) DeepLink(r provider.Resource) string { return "" }

// openSyncDB 建内存库并建出 cloud_account + cloud_resource（夹具参照
// cloud 模块既有测试：AutoMigrate 建表，唯一索引随模型声明生效）。
func openSyncDB(t *testing.T) *gorm.DB {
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

// sealPair 用测试主密钥封一对可用密文（与 AKMasterKey 环境变量同一把钥匙）。
func sealPair(t *testing.T) (akCipher, skCipher string) {
	t.Helper()
	enc, err := NewEncryptor(testMasterKey)
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	akCipher, err = enc.Encrypt(fakeAK)
	if err != nil {
		t.Fatalf("encrypt ak: %v", err)
	}
	skCipher, err = enc.Encrypt(fakeSK)
	if err != nil {
		t.Fatalf("encrypt sk: %v", err)
	}
	return akCipher, skCipher
}

// seedSyncAccount 落一条云账号，返回其 id。akCipher/skCipher 传原始密文，
// 便于测试注入「解密必败」的坏密文。
func seedSyncAccount(t *testing.T, db *gorm.DB, status int, akCipher, skCipher string) int {
	t.Helper()
	row := models.CloudAccount{
		CustomerId: 7,
		Provider:   "aliyun",
		AkTail:     "tail",
		AkCipher:   akCipher,
		SkCipher:   skCipher,
		Status:     status,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("seed cloud_account: %v", err)
	}
	return row.Id
}

// TestUpsertIdempotent 假 Provider 返回同一批资源（第二次换字段值，
// provider/type 也换成不同值）：两次 SyncAll 后行数不变，可变字段取
// 第二次值，provider/type 保持初值不被覆盖；成本价来自 GetBilling。
func TestUpsertIdempotent(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", string(testMasterKey))
	db := openSyncDB(t)
	akCipher, skCipher := sealPair(t)
	seedSyncAccount(t, db, models.AccountStatusEnabled, akCipher, skCipher)

	expire1 := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	p := &fakeSyncProvider{resources: []provider.Resource{
		{Provider: "aliyun", Type: provider.TypeECS, InstanceId: "i-001", Name: "旧名字", Region: "cn-hangzhou", Spec: "ecs.g6.large", ExpireAt: &expire1},
		{Provider: "aliyun", Type: provider.TypeDomain, InstanceId: "d-001", Name: "a.com", Region: "", Spec: ""},
	}}
	if err := SyncAll(db, p); err != nil {
		t.Fatalf("第一次 SyncAll: %v", err)
	}
	var count int64
	if err := db.Model(&models.CloudResource{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("第一次同步后行数 = %d, want 2", count)
	}

	// 第二批：同实例 ID，可变字段全部变化；provider/type 故意取不同值，
	// 钉住 upsert 冲突更新时不覆盖它们的初值。
	expire2 := time.Date(2028, 5, 2, 0, 0, 0, 0, time.UTC)
	p.resources = []provider.Resource{
		{Provider: "other-cloud", Type: provider.TypeOSS, InstanceId: "i-001", Name: "新名字", Region: "cn-beijing", Spec: "ecs.g7.xlarge", ExpireAt: &expire2},
		{Provider: "other-cloud", Type: provider.TypeCert, InstanceId: "d-001", Name: "a.com", Region: "global", Spec: "premium"},
	}
	if err := SyncAll(db, p); err != nil {
		t.Fatalf("第二次 SyncAll: %v", err)
	}
	if err := db.Model(&models.CloudResource{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("第二次同步后行数 = %d, want 2（upsert 幂等）", count)
	}

	var got models.CloudResource
	if err := db.Where("instance_id = ?", "i-001").First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "新名字" || got.Region != "cn-beijing" || got.Spec != "ecs.g7.xlarge" {
		t.Fatalf("字段未取第二次值: name=%q region=%q spec=%q", got.Name, got.Region, got.Spec)
	}
	if got.ExpireAt == nil || !got.ExpireAt.Equal(expire2) {
		t.Fatalf("expire_at 未取第二次值: %v", got.ExpireAt)
	}
	if got.CostPrice != 42 {
		t.Fatalf("cost_price = %v, want 42（应来自 GetBilling）", got.CostPrice)
	}
	// 第二次同步传入了不同的 provider/type——库内必须仍是第一次落库的初值
	// （upsert 更新集不含这两列，防同步漂移覆盖资源归类）。
	if got.Provider != "aliyun" || got.Type != provider.TypeECS {
		t.Fatalf("provider/type 应保持初值, got %q/%q, want aliyun/%q", got.Provider, got.Type, provider.TypeECS)
	}
}

// TestUpsertKeepsSalePrice 先手工设 sale_price=99，再同步：
// 售价仍是 99（同步 upsert 不得覆盖已手工设置的售价，R2-11 语义）。
func TestUpsertKeepsSalePrice(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", string(testMasterKey))
	db := openSyncDB(t)
	akCipher, skCipher := sealPair(t)
	seedSyncAccount(t, db, models.AccountStatusEnabled, akCipher, skCipher)

	expire := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	p := &fakeSyncProvider{resources: []provider.Resource{
		{Provider: "aliyun", Type: provider.TypeECS, InstanceId: "i-001", Name: "第一次", Region: "cn-hangzhou", Spec: "ecs.g6.large", ExpireAt: &expire},
	}}
	if err := SyncAll(db, p); err != nil {
		t.Fatalf("第一次 SyncAll: %v", err)
	}
	if err := db.Model(&models.CloudResource{}).Where("instance_id = ?", "i-001").
		Update("sale_price", 99).Error; err != nil {
		t.Fatalf("手工设置售价: %v", err)
	}

	p.resources = []provider.Resource{
		{Provider: "aliyun", Type: provider.TypeECS, InstanceId: "i-001", Name: "第二次", Region: "cn-beijing", Spec: "ecs.g7.xlarge", ExpireAt: &expire},
	}
	if err := SyncAll(db, p); err != nil {
		t.Fatalf("第二次 SyncAll: %v", err)
	}

	var got models.CloudResource
	if err := db.Where("instance_id = ?", "i-001").First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.SalePrice != 99 {
		t.Fatalf("同步覆盖了手工售价: sale_price = %v, want 99", got.SalePrice)
	}
	if got.Name != "第二次" {
		t.Fatalf("其余字段应刷新: name = %q", got.Name)
	}
}

// TestSyncAllSkipsDisabledAccount status=2 的云账号不参与同步。
func TestSyncAllSkipsDisabledAccount(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", string(testMasterKey))
	db := openSyncDB(t)
	akCipher, skCipher := sealPair(t)
	seedSyncAccount(t, db, models.AccountStatusEnabled, akCipher, skCipher)
	seedSyncAccount(t, db, models.AccountStatusDisabled, akCipher, skCipher)

	p := &fakeSyncProvider{resources: []provider.Resource{
		{Provider: "aliyun", Type: provider.TypeOSS, InstanceId: "bucket-a", Name: "bucket-a", Region: "oss-cn-hangzhou", Spec: "Standard"},
	}}
	if err := SyncAll(db, p); err != nil {
		t.Fatalf("SyncAll: %v", err)
	}

	if len(p.calls) != 1 {
		t.Fatalf("ListResources 调用次数 = %d, want 1（停用账号不应被同步）", len(p.calls))
	}
	var count int64
	if err := db.Model(&models.CloudResource{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("资源行数 = %d, want 1", count)
	}
}

// TestSyncAllContinuesOnCredentialError 一个账号解密失败（坏密文），
// 另一个账号仍被同步：整体不中断、返回 nil，且凭据是解密后的明文。
func TestSyncAllContinuesOnCredentialError(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", string(testMasterKey))
	db := openSyncDB(t)
	badAk, badSk := "not-base64!!!", "not-base64!!!"
	seedSyncAccount(t, db, models.AccountStatusEnabled, badAk, badSk)
	akCipher, skCipher := sealPair(t)
	seedSyncAccount(t, db, models.AccountStatusEnabled, akCipher, skCipher)

	p := &fakeSyncProvider{resources: []provider.Resource{
		{Provider: "aliyun", Type: provider.TypeCert, InstanceId: "cert-001", Name: "*.a.com", Region: "cn-hangzhou", Spec: "DigiCert"},
	}}
	if err := SyncAll(db, p); err != nil {
		t.Fatalf("解密失败不应中断整体: %v", err)
	}

	if len(p.calls) != 1 {
		t.Fatalf("ListResources 调用次数 = %d, want 1（坏密文账号应被跳过）", len(p.calls))
	}
	if p.calls[0].AccessKeyId != fakeAK || p.calls[0].AccessKeySecret != fakeSK {
		t.Fatal("传给 Provider 的凭据应是解密后的明文")
	}
	var count int64
	if err := db.Model(&models.CloudResource{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("资源行数 = %d, want 1（好账号的批次应全部落库）", count)
	}
}
