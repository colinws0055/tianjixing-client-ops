package apis

import (
	"fmt"
	"net/http"
	"testing"

	auditmodels "tianjixing/client-ops/app/audit/models"
)

// 售价审计写库失败不得阻断业务；审计表可用时记录旧/新售价标量 JSON。
func TestResourcePriceAuditAndFailureIsolation(t *testing.T) {
	db := openResourceDB(t)
	r := serveCloudResource(t, db)
	acct := seedAccount(t, db, 7)
	id := seedResource(t, db, acct, 1, "ecs", 100, 50)

	// 故意不建 audit_log：第一次改价仍须成功，钉住「审计可用性低于业务」。
	body := doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-resource/price",
		fmt.Sprintf(`{"resourceId":%d,"salePrice":88.5}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("审计表缺失时设置售价业务码 = %d, want 200：%s", got, body)
	}

	if err := db.AutoMigrate(&auditmodels.AuditLog{}); err != nil {
		t.Fatalf("automigrate audit_log: %v", err)
	}
	body = doCloudRequest(t, r, http.MethodPut, "/api/v1/cloud-resource/price",
		fmt.Sprintf(`{"resourceId":%d,"salePrice":120}`, id))
	if got := bizCode(t, body); got != http.StatusOK {
		t.Fatalf("第二次设置售价业务码 = %d, want 200：%s", got, body)
	}
	logs := cloudAuditLogs(t, db)
	if len(logs) != 1 {
		t.Fatalf("price_set 审计行数 = %d, want 1", len(logs))
	}
	row := logs[0]
	if row.Event != "price_set" || row.ObjectType != "cloud_resource" || row.ObjectId != id {
		t.Errorf("售价审计定位字段 = %+v", row)
	}
	if row.OldValue != "88.5" || row.NewValue != "120" {
		t.Errorf("售价审计 old/new = %q/%q, want 88.5/120", row.OldValue, row.NewValue)
	}
}
