package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"gorm.io/gorm"

	alertmodels "tianjixing/client-ops/app/alert/models"
	dto "tianjixing/client-ops/app/alert/service/dto"
	"tianjixing/client-ops/common/actions"
	cdto "tianjixing/client-ops/common/dto"
)

// claimAllowAll 不做数据范围过滤的 scope，等价于「全部」数据权限。
func claimAllowAll(d *gorm.DB) *gorm.DB { return d }

// claimSelfScope 与生产路径一致：开启数据权限，按「本人」范围（create_by = 用户）
// 过滤 alert_record（checklist/service/status_test.go 的 selfScopeOn 同款写法）。
func claimSelfScope(t *testing.T, userId int) func(*gorm.DB) *gorm.DB {
	t.Helper()
	prev := config.ApplicationConfig.EnableDP
	config.ApplicationConfig.EnableDP = true
	t.Cleanup(func() { config.ApplicationConfig.EnableDP = prev })
	return actions.Permission("alert_record", &actions.DataPermission{DataScope: actions.DataScopeSelf, UserId: userId})
}

// insertRecord 直接落一行提醒记录，状态与归属由用例指定。
func insertRecord(t *testing.T, db *gorm.DB, idemKey, typeName string, objectId int, objectName string, days int, status string, createBy int) alertmodels.AlertRecord {
	t.Helper()
	record := alertmodels.AlertRecord{
		Type:       typeName,
		ObjectId:   objectId,
		ObjectName: objectName,
		IdemKey:    idemKey,
		Days:       days,
		Status:     status,
	}
	record.CreateBy = createBy
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("insert alert_record: %v", err)
	}
	return record
}

// searchRecords 按 RecordSearch 声明的过滤条件查库——通用 Index 的
// MakeCondition 由此生成，这里钉住 search tag 的过滤行为。
func searchRecords(t *testing.T, db *gorm.DB, req *dto.RecordSearch) []alertmodels.AlertRecord {
	t.Helper()
	var rows []alertmodels.AlertRecord
	err := db.Model(&alertmodels.AlertRecord{}).
		Scopes(cdto.MakeCondition(req.GetNeedSearch())).Find(&rows).Error
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	return rows
}

// 认领 pending 记录：置 claimed，claimed_by/claimed_at 落库正确，其余字段不动。
func TestClaimRecordPendingSetsClaimedFields(t *testing.T) {
	db := openScanDB(t)
	record := insertRecord(t, db, "resource_expire:1:30", alertmodels.TypeResourceExpire, 1, "生产 ECS", 30, alertmodels.StatusPending, 0)

	before := time.Now()
	if err := ClaimRecord(db, record.Id, 7, claimAllowAll); err != nil {
		t.Fatalf("认领 pending 应成功：%v", err)
	}
	var updated alertmodels.AlertRecord
	if err := db.First(&updated, record.Id).Error; err != nil {
		t.Fatal(err)
	}
	if updated.Status != alertmodels.StatusClaimed {
		t.Fatalf("status = %q, want claimed", updated.Status)
	}
	if updated.ClaimedBy != 7 {
		t.Fatalf("claimed_by = %d, want 7", updated.ClaimedBy)
	}
	if updated.ClaimedAt == nil || updated.ClaimedAt.Before(before) {
		t.Fatalf("claimed_at 未正确落库：%v（before=%v）", updated.ClaimedAt, before)
	}
	if updated.ObjectName != "生产 ECS" || updated.Days != 30 || updated.Type != alertmodels.TypeResourceExpire {
		t.Fatalf("认领不得改动其余字段：%+v", updated)
	}
}

// pending 与 sent 均可认领（发送成功与待发送/失败重试两条来路都允许人工认领）。
func TestClaimRecordAllowsPendingAndSent(t *testing.T) {
	db := openScanDB(t)
	pending := insertRecord(t, db, "resource_expire:1:30", alertmodels.TypeResourceExpire, 1, "生产 ECS", 30, alertmodels.StatusPending, 0)
	sent := insertRecord(t, db, "resource_expire:2:30", alertmodels.TypeResourceExpire, 2, "备用 ECS", 30, alertmodels.StatusSent, 0)

	for _, r := range []alertmodels.AlertRecord{pending, sent} {
		if err := ClaimRecord(db, r.Id, 7, claimAllowAll); err != nil {
			t.Fatalf("认领 %s 应成功（id=%d）：%v", r.Status, r.Id, err)
		}
		var updated alertmodels.AlertRecord
		if err := db.First(&updated, r.Id).Error; err != nil {
			t.Fatal(err)
		}
		if updated.Status != alertmodels.StatusClaimed {
			t.Fatalf("id=%d status = %q, want claimed", r.Id, updated.Status)
		}
	}
}

// 已认领/已静默的记录拒绝再认领（ErrInvalidClaim，信息含当前状态），
// 且不覆盖原认领人、不改状态。
func TestClaimRecordRejectsClaimedAndMuted(t *testing.T) {
	db := openScanDB(t)
	claimed := insertRecord(t, db, "resource_expire:1:30", alertmodels.TypeResourceExpire, 1, "生产 ECS", 30, alertmodels.StatusClaimed, 0)
	// 预置原认领人，断言被拒后不被覆盖。
	if err := db.Model(&alertmodels.AlertRecord{}).Where("id = ?", claimed.Id).
		Updates(map[string]any{"claimed_by": 3, "claimed_at": scanTestNow}).Error; err != nil {
		t.Fatal(err)
	}
	muted := insertRecord(t, db, "resource_expire:2:30", alertmodels.TypeResourceExpire, 2, "备用 ECS", 30, alertmodels.StatusMuted, 0)

	for _, r := range []alertmodels.AlertRecord{claimed, muted} {
		err := ClaimRecord(db, r.Id, 7, claimAllowAll)
		if !errors.Is(err, ErrInvalidClaim) {
			t.Fatalf("id=%d 认领 %s 应被拒（ErrInvalidClaim），得到 %v", r.Id, r.Status, err)
		}
		if !strings.Contains(err.Error(), r.Status) {
			t.Errorf("错误信息应含当前状态「%s」：%v", r.Status, err)
		}
	}
	var row alertmodels.AlertRecord
	if err := db.First(&row, claimed.Id).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != alertmodels.StatusClaimed || row.ClaimedBy != 3 || row.ClaimedAt == nil || !row.ClaimedAt.Equal(scanTestNow) {
		t.Fatalf("被拒后原认领信息被改动：%+v", row)
	}
}

// 数据范围外或不存在视同不存在（ErrRecordNotFound → 404 口径）。
func TestClaimRecordOutOfScopeIsNotFound(t *testing.T) {
	db := openScanDB(t)
	other := insertRecord(t, db, "resource_expire:1:30", alertmodels.TypeResourceExpire, 1, "他人认领的记录", 30, alertmodels.StatusPending, 2)
	scope := claimSelfScope(t, 1)
	if err := ClaimRecord(db, other.Id, 1, scope); !errors.Is(err, ErrRecordNotFound) {
		t.Fatalf("本人范围认领他人记录应返回 ErrRecordNotFound，得到 %v", err)
	}
	var row alertmodels.AlertRecord
	if err := db.First(&row, other.Id).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != alertmodels.StatusPending || row.ClaimedBy != 0 {
		t.Fatalf("越权认领后行被改动：%+v", row)
	}
	if err := ClaimRecord(db, 999, 1, claimAllowAll); !errors.Is(err, ErrRecordNotFound) {
		t.Fatalf("认领不存在的 id 应返回 ErrRecordNotFound，得到 %v", err)
	}
}

// 认领即静默（F18 端到端，走真实 ScanAll）：认领后同对象同类型零生成、
// 零发送——哪怕时间推进让更低档位也命中。
func TestClaimSilencesFutureScan(t *testing.T) {
	db := openScanDB(t)
	seedScanRule(t, db, alertmodels.TypeResourceExpire, "[1,7,30]", "https://example.test/wecom")
	seedScanResource(t, db, seedScanAccount(t, db), "生产 ECS", timePointer(scanTestNow.Add(8*24*time.Hour)), 0)
	sender := &fakeWeComSender{}

	created, sent, err := ScanAll(db, scanTestNow, sender)
	if err != nil || created != 1 || sent != 1 {
		t.Fatalf("认领前 ScanAll = (%d, %d, %v), want (1, 1, nil)", created, sent, err)
	}
	var record alertmodels.AlertRecord
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != alertmodels.StatusSent {
		t.Fatalf("发送成功后 status = %q, want sent", record.Status)
	}
	if err := ClaimRecord(db, record.Id, 7, claimAllowAll); err != nil {
		t.Fatalf("认领 sent 记录：%v", err)
	}

	// 时间推进 5 天：剩余 3 天到期，最小命中档位为 1。若静默失效，
	// 会为档位 1 新插记录并重发。
	later := scanTestNow.Add(5 * 24 * time.Hour)
	created, sent, err = ScanAll(db, later, sender)
	if err != nil || created != 0 || sent != 0 {
		t.Fatalf("认领后 ScanAll = (%d, %d, %v), want (0, 0, nil)", created, sent, err)
	}
	var count int64
	if err := db.Model(&alertmodels.AlertRecord{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("认领后 alert_record 行数 = %d, want 1（零新生成）", count)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("认领后不应再发送，sender 调用次数 = %d, want 1", len(sender.messages))
	}
}

// 列表过滤（通用 Index 的 MakeCondition 由 RecordSearch 的 search tag 生成）：
// status/type 单独与组合过滤均正确。
func TestRecordSearchFilters(t *testing.T) {
	db := openScanDB(t)
	insertRecord(t, db, "resource_expire:1:30", alertmodels.TypeResourceExpire, 1, "资源甲", 30, alertmodels.StatusPending, 0)
	insertRecord(t, db, "ak_expire:2:7", alertmodels.TypeAkExpire, 2, "账号乙", 7, alertmodels.StatusSent, 0)
	insertRecord(t, db, "resource_expire:3:7", alertmodels.TypeResourceExpire, 3, "资源丙", 7, alertmodels.StatusClaimed, 0)

	claimed := searchRecords(t, db, &dto.RecordSearch{Status: alertmodels.StatusClaimed})
	if len(claimed) != 1 || claimed[0].ObjectName != "资源丙" {
		t.Fatalf("status=claimed 过滤结果不符：%v", claimed)
	}
	ak := searchRecords(t, db, &dto.RecordSearch{Type: alertmodels.TypeAkExpire})
	if len(ak) != 1 || ak[0].ObjectName != "账号乙" {
		t.Fatalf("type=ak_expire 过滤结果不符：%v", ak)
	}
	both := searchRecords(t, db, &dto.RecordSearch{Status: alertmodels.StatusSent, Type: alertmodels.TypeAkExpire})
	if len(both) != 1 || both[0].ObjectName != "账号乙" {
		t.Fatalf("status+type 组合过滤结果不符：%v", both)
	}
}
