package apis

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	auditmodels "tianjixing/client-ops/app/audit/models"
	"tianjixing/client-ops/app/cloud/models"
)

// cloudAuditLogRow 是测试侧审计表投影，避免用被测实现构造期望值。
type cloudAuditLogRow struct {
	Id         int
	Event      string
	ObjectType string
	ObjectId   int
	OldValue   string
	NewValue   string
}

func (*cloudAuditLogRow) TableName() string { return "audit_log" }

func cloudAuditLogs(t *testing.T, db *gorm.DB) []cloudAuditLogRow {
	t.Helper()
	var rows []cloudAuditLogRow
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("读取 audit_log: %v", err)
	}
	return rows
}

// assertCloudAuditKeys 钉死 AK 审计白名单：多一个字段（尤其密文/明文键）即失败。
func assertCloudAuditKeys(t *testing.T, raw string, wantTail, wantPurpose string, wantStatus int) {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("审计值不是合法 JSON：%q: %v", raw, err)
	}
	wantKeys := map[string]bool{"akTail": true, "purpose": true, "expireAt": true, "status": true}
	if len(value) != len(wantKeys) {
		t.Fatalf("AK 审计键数 = %d, want 4：%v", len(value), value)
	}
	for key := range value {
		if !wantKeys[key] {
			t.Errorf("AK 审计出现非白名单键 %q", key)
		}
	}
	if value["akTail"] != wantTail || value["purpose"] != wantPurpose || value["status"] != float64(wantStatus) {
		t.Errorf("AK 审计内容 = %v, want akTail=%q purpose=%q status=%d", value, wantTail, wantPurpose, wantStatus)
	}
	if _, ok := value["expireAt"]; !ok {
		t.Error("AK 审计缺少 expireAt 键（null 也必须保留）")
	}
}

// AK 增/改/删各落一行，old/new 只含 akTail/purpose/expireAt/status 四键。
func TestAccountOperationsWriteMaskedAuditLogs(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", testMasterKey)
	db := openCloudDB(t)
	if err := db.AutoMigrate(&auditmodels.AuditLog{}); err != nil {
		t.Fatalf("automigrate audit_log: %v", err)
	}
	r := serveCloudAccount(t, db)
	id := createViaAPI(t, r, 7)

	logs := cloudAuditLogs(t, db)
	if len(logs) != 1 || logs[0].Event != "ak_create" || logs[0].ObjectType != "cloud_account" || logs[0].ObjectId != id {
		t.Fatalf("创建后的审计行 = %+v, want 一行 ak_create/cloud_account/%d", logs, id)
	}
	if logs[0].OldValue != "null" {
		t.Errorf("创建 old = %q, want null", logs[0].OldValue)
	}
	assertCloudAuditKeys(t, logs[0].NewValue, fakeAK[len(fakeAK)-4:], "生产环境", models.AccountStatusEnabled)

	body := doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-account",
		fmt.Sprintf(`{"id":%d,"purpose":"备用环境","expireAt":"2030-01-02T03:04:05Z","status":2,"accessKey":%q,"secretKey":%q}`, id, fakeAK2, fakeSK2))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("更新失败：%s", body)
	}
	logs = cloudAuditLogs(t, db)
	if len(logs) != 2 || logs[1].Event != "ak_update" || logs[1].ObjectId != id {
		t.Fatalf("更新后的审计行 = %+v, want 第二行 ak_update", logs)
	}
	assertCloudAuditKeys(t, logs[1].OldValue, fakeAK[len(fakeAK)-4:], "生产环境", models.AccountStatusEnabled)
	assertCloudAuditKeys(t, logs[1].NewValue, fakeAK2[len(fakeAK2)-4:], "备用环境", models.AccountStatusDisabled)
	var updated map[string]any
	if err := json.Unmarshal([]byte(logs[1].NewValue), &updated); err != nil {
		t.Fatal(err)
	}
	wantTime, _ := time.Parse(time.RFC3339, "2030-01-02T03:04:05Z")
	if updated["expireAt"] != wantTime.Format(time.RFC3339) {
		t.Errorf("更新 expireAt = %v, want %s", updated["expireAt"], wantTime.Format(time.RFC3339))
	}

	body = doCloudRequest(t, r, http.MethodDelete, "/api/v1/cloud-account", fmt.Sprintf(`{"id":%d}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("删除失败：%s", body)
	}
	logs = cloudAuditLogs(t, db)
	if len(logs) != 3 || logs[2].Event != "ak_delete" || logs[2].ObjectId != id {
		t.Fatalf("删除后的审计行 = %+v, want 第三行 ak_delete", logs)
	}
	assertCloudAuditKeys(t, logs[2].OldValue, fakeAK2[len(fakeAK2)-4:], "备用环境", models.AccountStatusDisabled)
	if logs[2].NewValue != "null" {
		t.Errorf("删除 new = %q, want null", logs[2].NewValue)
	}
	for _, row := range logs {
		for _, secret := range []string{fakeAK, fakeSK, fakeAK2, fakeSK2} {
			if strings.Contains(row.OldValue, secret) || strings.Contains(row.NewValue, secret) {
				t.Fatalf("审计值含完整 AK/SK：old=%q new=%q", row.OldValue, row.NewValue)
			}
		}
	}
}
