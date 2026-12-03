package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	alertmodels "tianjixing/client-ops/app/alert/models"
	cloudmodels "tianjixing/client-ops/app/cloud/models"
	contractmodels "tianjixing/client-ops/app/contract/models"
	customermodels "tianjixing/client-ops/app/customer/models"
)

var scanTestNow = time.Date(2026, 11, 15, 9, 0, 0, 0, time.Local)

type sentMessage struct {
	webhook string
	content string
}

// fakeWeComSender 只替换外部企微 HTTP 调用，数据库与扫描流程均运行真实实现。
type fakeWeComSender struct {
	messages []sentMessage
	err      error
}

func (f *fakeWeComSender) Send(_ context.Context, webhook, content string) error {
	f.messages = append(f.messages, sentMessage{webhook: webhook, content: content})
	return f.err
}

func openScanDB(t *testing.T) *gorm.DB {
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
	if err := db.AutoMigrate(
		&alertmodels.AlertRule{}, &alertmodels.AlertRecord{},
		&cloudmodels.CloudAccount{}, &cloudmodels.CloudResource{},
		&contractmodels.Contract{}, &customermodels.Customer{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func seedScanRule(t *testing.T, db *gorm.DB, typeName, days, webhook string) alertmodels.AlertRule {
	t.Helper()
	rule := alertmodels.AlertRule{
		Type:           typeName,
		Days:           days,
		UsageThreshold: 1000,
		Webhook:        webhook,
		Status:         alertmodels.RuleStatusEnabled,
	}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatalf("seed alert_rule: %v", err)
	}
	return rule
}

func seedScanResource(t *testing.T, db *gorm.DB, accountId int, name string, expireAt *time.Time, cost float64) cloudmodels.CloudResource {
	t.Helper()
	resource := cloudmodels.CloudResource{
		AccountId:  accountId,
		Provider:   "aliyun",
		Type:       "ecs",
		InstanceId: name,
		Name:       name,
		ExpireAt:   expireAt,
		CostPrice:  cost,
	}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatalf("seed cloud_resource: %v", err)
	}
	return resource
}

// seedScanAccount 建一个启用状态的云账号并返回其 id。C1 后扫描器只认
// 「归属未软删且启用账号」的资源，到期/幂等类用例的资源必须挂在活账号名下。
func seedScanAccount(t *testing.T, db *gorm.DB) int {
	t.Helper()
	account := cloudmodels.CloudAccount{CustomerId: 1, Provider: "aliyun", Purpose: "生产账号", Status: cloudmodels.AccountStatusEnabled}
	if err := db.Create(&account).Error; err != nil {
		t.Fatalf("seed cloud_account: %v", err)
	}
	return account.Id
}

func timePointer(value time.Time) *time.Time { return &value }

func scanHitDays(hits []Hit) []int {
	days := make([]int, 0, len(hits))
	for _, hit := range hits {
		days = append(days, hit.Days)
	}
	return days
}

// 同一幂等键第二次扫描不得重复插行或重发；若去重只查对象而漏掉 days，
// 或发送前未判断既有状态，本测试都会失败。
func TestScanIdempotentSameKey(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")
	seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
	sender := &fakeWeComSender{}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil || created != 1 || sent != 1 {
		t.Fatalf("第一次 ScanAll = (%d, %d, %v), want (1, 1, nil)", created, sent, err)
	}
	created, sent, err = ScanAll(db, scanTestNow, sender)
	if err != nil || created != 0 || sent != 0 {
		t.Fatalf("第二次 ScanAll = (%d, %d, %v), want (0, 0, nil)", created, sent, err)
	}

	var count int64
	if err := db.Model(&alertmodels.AlertRecord{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("alert_record 行数 = %d, want 1", count)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("sender 调用次数 = %d, want 1", len(sender.messages))
	}
}

// 同对象同类型已有 claimed 或 muted 记录时，任意档位都保持静默。
func TestScanClaimsSilence(t *testing.T) {
	for _, status := range []string{alertmodels.StatusClaimed, alertmodels.StatusMuted} {
		t.Run(status, func(t *testing.T) {
			db := openScanDB(t)
			seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")
			resource := seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
			record := alertmodels.AlertRecord{
				RuleId: 1, Type: alertmodels.TypeResourceExpire, ObjectId: resource.Id,
				ObjectName: resource.Name, IdemKey: fmt.Sprintf("resource_expire:%d:1", resource.Id), Days: 1,
				Status: status,
			}
			if err := db.Create(&record).Error; err != nil {
				t.Fatalf("seed alert_record: %v", err)
			}
			sender := &fakeWeComSender{}

			created, sent, err := ScanAll(db, scanTestNow, sender)
			if err != nil || created != 0 || sent != 0 {
				t.Fatalf("ScanAll = (%d, %d, %v), want (0, 0, nil)", created, sent, err)
			}
			var count int64
			if err := db.Model(&alertmodels.AlertRecord{}).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if count != 1 || len(sender.messages) != 0 {
				t.Fatalf("静默后记录数=%d、sender 调用=%d, want 1、0", count, len(sender.messages))
			}
		})
	}
}

// Webhook 空串只落 pending，不调用 sender。
func TestScanSendsOnlyWebhookConfigured(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "")
	seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
	sender := &fakeWeComSender{}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil || created != 1 || sent != 0 {
		t.Fatalf("ScanAll = (%d, %d, %v), want (1, 0, nil)", created, sent, err)
	}
	if len(sender.messages) != 0 {
		t.Fatalf("Webhook 空串仍调用 sender %d 次", len(sender.messages))
	}
	var record alertmodels.AlertRecord
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != alertmodels.StatusPending {
		t.Fatalf("status = %q, want pending", record.Status)
	}
}

// sender 为 nil 与 Webhook 空串同路径：只落库，不 panic、不发送。
func TestScanNilSenderOnlyPersists(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")
	seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)

	created, sent, err := ScanAll(db, scanTestNow, nil)
	if err != nil || created != 1 || sent != 0 {
		t.Fatalf("ScanAll = (%d, %d, %v), want (1, 0, nil)", created, sent, err)
	}
	var record alertmodels.AlertRecord
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != alertmodels.StatusPending {
		t.Fatalf("status = %q, want pending", record.Status)
	}
}

// 发送成功必须落 sent，并保存对象、规则、档位与精确幂等键。
func TestScanMarksSentOnSuccess(t *testing.T) {
	db := openScanDB(t)
	rule := seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")
	resource := seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
	sender := &fakeWeComSender{}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil || created != 1 || sent != 1 {
		t.Fatalf("ScanAll = (%d, %d, %v), want (1, 1, nil)", created, sent, err)
	}
	var record alertmodels.AlertRecord
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.RuleId != rule.Id || record.Type != alertmodels.TypeResourceExpire ||
		record.ObjectId != resource.Id || record.ObjectName != "生产 ECS" ||
		record.IdemKey != fmt.Sprintf("resource_expire:%d:30", resource.Id) || record.Days != 30 ||
		record.Webhook != rule.Webhook || record.Status != alertmodels.StatusSent {
		t.Fatalf("提醒记录字段不符: %+v", record)
	}
	if len(sender.messages) != 1 || sender.messages[0].webhook != rule.Webhook {
		t.Fatalf("sender 收到消息不符: %+v", sender.messages)
	}
	content := sender.messages[0].content
	for _, want := range []string{"【到期提醒】", "生产 ECS", "30 天后到期", "2026-11-23", "后台认领：提醒管理-认领"} {
		if !strings.Contains(content, want) {
			t.Errorf("企微文案缺少 %q: %s", want, content)
		}
	}
}

// 发送失败保留 pending；下一次扫描按同幂等键重试，成功后只更新原行为 sent。
func TestScanPendingOnSendFailure(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")
	seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
	sender := &fakeWeComSender{err: errors.New("企微不可用")}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil || created != 1 || sent != 0 {
		t.Fatalf("失败时 ScanAll = (%d, %d, %v), want (1, 0, nil)", created, sent, err)
	}
	var record alertmodels.AlertRecord
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != alertmodels.StatusPending {
		t.Fatalf("发送失败后 status = %q, want pending", record.Status)
	}

	sender.err = nil
	created, sent, err = ScanAll(db, scanTestNow, sender)
	if err != nil || created != 0 || sent != 1 {
		t.Fatalf("重试 ScanAll = (%d, %d, %v), want (0, 1, nil)", created, sent, err)
	}
	if len(sender.messages) != 2 {
		t.Fatalf("sender 调用次数 = %d, want 2（首次失败 + 重试成功）", len(sender.messages))
	}
	var count int64
	if err := db.Model(&alertmodels.AlertRecord{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 || record.Status != alertmodels.StatusSent {
		t.Fatalf("重试后记录数=%d、status=%q, want 1、sent", count, record.Status)
	}
}

// 到期档位按 expire_at-now<=days 判定，且只取满足条件的最小档位（I1）：
// 8 天只命中 30，7 天仅命中 7（不再连发 7/30），5 天仅命中 7，
// 1 天仅命中 1（不再连发全部），31 天不命中；每个用例独立数据库避免唯一键串扰。
func TestScanResourceExpireThresholds(t *testing.T) {
	tests := []struct {
		name    string
		expires time.Duration
		want    []int
	}{
		{name: "8天仅命中30", expires: 8 * 24 * time.Hour, want: []int{30}},
		{name: "7天仅命中7", expires: 7 * 24 * time.Hour, want: []int{7}},
		{name: "5天仅命中7", expires: 5 * 24 * time.Hour, want: []int{7}},
		{name: "1天仅命中1", expires: 24 * time.Hour, want: []int{1}},
		{name: "31天不命中", expires: 31 * 24 * time.Hour, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openScanDB(t)
			rule := seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "")
			seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(tt.expires)), 0)
			hits, err := scanResourceExpire(db, scanTestNow, rule)
			if err != nil {
				t.Fatalf("scanResourceExpire: %v", err)
			}
			if got := scanHitDays(hits); !slices.Equal(got, tt.want) {
				t.Fatalf("命中档位 = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScanResourceExpireRequiresExpireAt(t *testing.T) {
	db := openScanDB(t)
	rule := seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "")
	seedScanResource(t, db, seedScanAccount(t, db), "按量资源", nil, 0)
	hits, err := scanResourceExpire(db, scanTestNow, rule)
	if err != nil || len(hits) != 0 {
		t.Fatalf("无到期日资源命中 = %+v, err=%v, want 无命中", hits, err)
	}
}

func TestScanAkExpireThresholds(t *testing.T) {
	tests := []struct {
		name    string
		expires time.Duration
		status  int
		want    []int
	}{
		{name: "8天仅命中30", expires: 8 * 24 * time.Hour, status: cloudmodels.AccountStatusEnabled, want: []int{30}},
		{name: "1天仅命中1", expires: 24 * time.Hour, status: cloudmodels.AccountStatusEnabled, want: []int{1}},
		{name: "31天不命中", expires: 31 * 24 * time.Hour, status: cloudmodels.AccountStatusEnabled, want: nil},
		{name: "停用账号不命中", expires: 8 * 24 * time.Hour, status: cloudmodels.AccountStatusDisabled, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openScanDB(t)
			rule := seedScanRule(t, db, alertmodels.TypeAkExpire, "[1,7,30]", "")
			account := cloudmodels.CloudAccount{CustomerId: 1, Provider: "aliyun", Purpose: "生产账号", ExpireAt: timePointer(scanTestNow.Add(tt.expires)), Status: tt.status}
			if err := db.Create(&account).Error; err != nil {
				t.Fatal(err)
			}
			hits, err := scanAkExpire(db, scanTestNow, rule)
			if err != nil {
				t.Fatalf("scanAkExpire: %v", err)
			}
			if got := scanHitDays(hits); !slices.Equal(got, tt.want) {
				t.Fatalf("命中档位 = %v, want %v", got, tt.want)
			}
			if len(hits) > 0 && (hits[0].ObjectId != account.Id || hits[0].ObjectName != "生产账号") {
				t.Fatalf("AK 命中对象不符: %+v", hits[0])
			}
		})
	}
}

func TestScanAnnualFeeExpireThresholds(t *testing.T) {
	tests := []struct {
		name    string
		expires *time.Time
		want    []int
	}{
		{name: "8天仅命中30", expires: timePointer(scanTestNow.Add(8 * 24 * time.Hour)), want: []int{30}},
		{name: "1天仅命中1", expires: timePointer(scanTestNow.Add(24 * time.Hour)), want: []int{1}},
		{name: "31天不命中", expires: timePointer(scanTestNow.Add(31 * 24 * time.Hour)), want: nil},
		{name: "无年费到期日不命中", expires: nil, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openScanDB(t)
			rule := seedScanRule(t, db, alertmodels.TypeAnnualFeeExpire, "[1,7,30]", "")
			contract := contractmodels.Contract{ContractName: "年度服务合同", CustomerId: 1, AnnualFeeDue: tt.expires}
			if err := db.Create(&contract).Error; err != nil {
				t.Fatal(err)
			}
			hits, err := scanAnnualFeeExpire(db, scanTestNow, rule)
			if err != nil {
				t.Fatalf("scanAnnualFeeExpire: %v", err)
			}
			if got := scanHitDays(hits); !slices.Equal(got, tt.want) {
				t.Fatalf("命中档位 = %v, want %v", got, tt.want)
			}
			if len(hits) > 0 && (hits[0].ObjectId != contract.ContractId || hits[0].ObjectName != "年度服务合同") {
				t.Fatalf("年费命中对象不符: %+v", hits[0])
			}
		})
	}
}

// 用量按账号聚合 CostPrice，严格超过阈值才命中；等于阈值不命中。
// 软删/停用账号的资源不参与聚合（C1）：软删账号名下资源不再引爆提醒。
func TestScanUsageThreshold(t *testing.T) {
	db := openScanDB(t)
	rule := seedScanRule(t, db, alertmodels.TypeUsageThreshold, "[0]", "")
	customer := customermodels.Customer{CompanyName: "测试客户"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	account := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "生产账号", Status: cloudmodels.AccountStatusEnabled}
	otherAccount := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "测试账号", Status: cloudmodels.AccountStatusEnabled}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&otherAccount).Error; err != nil {
		t.Fatal(err)
	}
	seedScanResource(t, db, account.Id, "ECS-A", nil, 600)
	seedScanResource(t, db, account.Id, "ECS-B", nil, 500)
	seedScanResource(t, db, otherAccount.Id, "ECS-C", nil, 1000)

	hits, err := scanUsageThreshold(db, scanTestNow, rule)
	if err != nil {
		t.Fatalf("scanUsageThreshold: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("用量命中数 = %d, want 1: %+v", len(hits), hits)
	}
	hit := hits[0]
	if hit.ObjectId != account.Id || hit.ObjectName != "测试客户/生产账号" || hit.Days != 0 || hit.ExpireAt != nil {
		t.Fatalf("用量命中字段不符: %+v", hit)
	}
}

// TestScanUsageThresholdIgnoresDeadAccounts 软删/停用账号的资源不参与
// 用量聚合（C1）：即便其名下资源成本远超阈值，也不产生用量命中。
func TestScanUsageThresholdIgnoresDeadAccounts(t *testing.T) {
	db := openScanDB(t)
	rule := seedScanRule(t, db, alertmodels.TypeUsageThreshold, "[0]", "")
	customer := customermodels.Customer{CompanyName: "测试客户"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	dead := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "已删账号", Status: cloudmodels.AccountStatusEnabled}
	if err := db.Create(&dead).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&cloudmodels.CloudAccount{}, dead.Id).Error; err != nil {
		t.Fatal(err)
	}
	disabled := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "停用账号", Status: cloudmodels.AccountStatusDisabled}
	if err := db.Create(&disabled).Error; err != nil {
		t.Fatal(err)
	}
	seedScanResource(t, db, dead.Id, "ECS-DEAD", nil, 5000)
	seedScanResource(t, db, disabled.Id, "ECS-DISABLED", nil, 5000)

	hits, err := scanUsageThreshold(db, scanTestNow, rule)
	if err != nil {
		t.Fatalf("scanUsageThreshold: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("软删/停用账号的资源不应命中: %+v", hits)
	}
}

func TestScanUsageThresholdMessage(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, alertmodels.TypeUsageThreshold, "[0]", "https://example.test/wecom")
	customer := customermodels.Customer{CompanyName: "测试客户"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	account := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "生产账号", Status: cloudmodels.AccountStatusEnabled}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	seedScanResource(t, db, account.Id, "ECS-A", nil, 1001)
	sender := &fakeWeComSender{}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil || created != 1 || sent != 1 {
		t.Fatalf("ScanAll = (%d, %d, %v), want (1, 1, nil)", created, sent, err)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("sender 调用次数 = %d, want 1", len(sender.messages))
	}
	for _, want := range []string{"【用量提醒】", "测试客户/生产账号", "已超阈值", "后台认领：提醒管理-认领"} {
		if !strings.Contains(sender.messages[0].content, want) {
			t.Errorf("用量文案缺少 %q: %s", want, sender.messages[0].content)
		}
	}
	var record alertmodels.AlertRecord
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.IdemKey != fmt.Sprintf("usage_threshold:%d:0", account.Id) || record.Days != 0 {
		t.Fatalf("用量幂等键或档位不符: %+v", record)
	}
}

// TestScanAllSkipsSoftDeletedAccountWithoutAborting C1 钉子：软删账号
// 名下挂着超阈值资源时，ScanAll 不报错，其余规则照常产记录。旧实现的
// 逐行回查 First 在软删账号上返回 ErrRecordNotFound，会让整轮扫描中止。
func TestScanAllSkipsSoftDeletedAccountWithoutAborting(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, alertmodels.TypeUsageThreshold, "[0]", "https://example.test/usage")
	seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")

	customer := customermodels.Customer{CompanyName: "测试客户"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	dead := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "已删账号", Status: cloudmodels.AccountStatusEnabled}
	if err := db.Create(&dead).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&cloudmodels.CloudAccount{}, dead.Id).Error; err != nil {
		t.Fatal(err)
	}
	// 软删账号名下资源超阈值（用量）且临近到期（资源到期）。
	seedScanResource(t, db, dead.Id, "ECS-DEAD", timePointer(scanTestNow.Add(8*24*time.Hour)), 9999)
	// 活账号名下资源：正常参与两类扫描。
	alive := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "生产账号", Status: cloudmodels.AccountStatusEnabled}
	if err := db.Create(&alive).Error; err != nil {
		t.Fatal(err)
	}
	aliveResource := seedScanResource(t, db, alive.Id, "ECS-ALIVE", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
	sender := &fakeWeComSender{}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil {
		t.Fatalf("软删账号不应让 ScanAll 报错: %v", err)
	}
	// 资源到期对活账号资源命中档位 30 一条；用量对活账号（成本 0）不命中。
	if created != 1 || sent != 1 {
		t.Fatalf("ScanAll = (%d, %d, %v), want (1, 1, nil)——软删账号资源跳过、活账号资源照常", created, sent, err)
	}
	var records []alertmodels.AlertRecord
	if err := db.Find(&records).Error; err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].ObjectId != aliveResource.Id || records[0].Type != alertmodels.TypeResourceExpire {
		t.Fatalf("只应为活账号资源落一行到期提醒: %+v", records)
	}
}

// TestScanResourceExpireIgnoresSoftDeletedAccountResources C1 钉子：
// 软删账号名下的到期资源不产生提醒（扫描层面直接跳过）。
func TestScanResourceExpireIgnoresSoftDeletedAccountResources(t *testing.T) {
	db := openScanDB(t)
	rule := seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "")
	customer := customermodels.Customer{CompanyName: "测试客户"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	dead := cloudmodels.CloudAccount{CustomerId: customer.CustomerId, Provider: "aliyun", Purpose: "已删账号", Status: cloudmodels.AccountStatusEnabled}
	if err := db.Create(&dead).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&cloudmodels.CloudAccount{}, dead.Id).Error; err != nil {
		t.Fatal(err)
	}
	seedScanResource(t, db, dead.Id, "死账号资源", timePointer(scanTestNow.Add(3*24*time.Hour)), 0)

	hits, err := scanResourceExpire(db, scanTestNow, rule)
	if err != nil {
		t.Fatalf("scanResourceExpire: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("软删账号名下资源不应产生到期提醒: %+v", hits)
	}
}

// 未知类型只跳过当前规则，不得阻断排在后面的合法规则。
func TestScanSkipsUnknownRuleType(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, "resource_expir", "[1,7,30]", "https://example.test/invalid")
	seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")
	seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
	sender := &fakeWeComSender{}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil || created != 1 || sent != 1 {
		t.Fatalf("ScanAll = (%d, %d, %v), want (1, 1, nil)", created, sent, err)
	}
	var records []alertmodels.AlertRecord
	if err := db.Find(&records).Error; err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Type != alertmodels.TypeResourceExpire {
		t.Fatalf("未知规则应被跳过、合法规则应落一行: %+v", records)
	}
	if len(sender.messages) != 1 || sender.messages[0].webhook != "https://example.test/wecom" {
		t.Fatalf("只有合法规则应发送一次: %+v", sender.messages)
	}
}

// 已过期时长不足一天也按一天计：36 小时向上取整为已过期 2 天。
func TestScanExpiredMessage(t *testing.T) {
	content := weComContent(alertmodels.TypeResourceExpire, Hit{
		ObjectName: "已过期 ECS",
		ExpireAt:   timePointer(scanTestNow.Add(-36 * time.Hour)),
		Days:       30,
	}, scanTestNow)
	if !strings.Contains(content, "已过期 2 天") {
		t.Fatalf("已过期文案不符: %s", content)
	}
	if strings.Contains(content, "30 天后到期") {
		t.Fatalf("已过期对象仍显示未来到期档位: %s", content)
	}
}

func TestWeComSenderSendsMarkdown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		var payload struct {
			MsgType  string `json:"msgtype"`
			Markdown struct {
				Content string `json:"content"`
			} `json:"markdown"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if payload.MsgType != "markdown" || payload.Markdown.Content != "提醒正文" {
			t.Errorf("企微请求体不符: %+v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer server.Close()

	if err := New().Send(context.Background(), server.URL, "提醒正文"); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

func TestWeComSenderRejectsFailureResponse(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "HTTP非200", status: http.StatusInternalServerError, body: `{"errcode":0}`},
		{name: "企微errcode非0", status: http.StatusOK, body: `{"errcode":93000,"errmsg":"invalid webhook"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			if err := New().Send(context.Background(), server.URL, "提醒正文"); err == nil {
				t.Fatal("失败响应被当作发送成功")
			}
		})
	}
}
