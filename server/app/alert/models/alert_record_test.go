package models

import (
	"encoding/json"
	"strings"
	"testing"
)

// Webhook 是企微推送目标地址，属于内部配置而非展示数据：提醒记录列表
// （通用 Action Index）直出模型序列化，Webhook 必须带 json:"-" 不下发
// （R4-0 移交项，webhook URL 含 key 参数，泄漏即泄漏推送凭据）。
// 断言采用「键集不含 webhook + 公共字段仍在」双向口径，防止序列化整体
// 失效导致的假绿。
func TestAlertRecordJSONOmitsWebhook(t *testing.T) {
	row := AlertRecord{
		Id:         3,
		RuleId:     1,
		Type:       TypeResourceExpire,
		ObjectId:   55,
		ObjectName: "ecs-web-1",
		IdemKey:    "resource_expire:55:7",
		Days:       7,
		Webhook:    "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=SECRET",
		Status:     StatusPending,
	}
	raw, err := json.Marshal(&row)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "webhook") {
		t.Fatalf("AlertRecord 序列化泄漏 webhook：%s", raw)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "ruleId", "type", "objectId", "objectName", "idemKey", "days", "status"} {
		if _, ok := m[key]; !ok {
			t.Errorf("公共字段 %q 应保留在序列化输出中", key)
		}
	}
}
