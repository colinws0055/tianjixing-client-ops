package dto

import (
	"strings"
	"testing"

	"tianjixing/client-ops/app/alert/models"
)

// ValidateDays 必须拒绝非数组、越界、非整数、重复及非严格递增输入；
// 否则扫描器会拿到无法解释或可能重复提醒的提前量配置。
func TestValidateDays(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "单日", raw: "[0]"},
		{name: "严格递增且含边界", raw: "[0, 1, 30, 365]"},
		{name: "空数组", raw: "[]"},
		{name: "空串", raw: "", wantErr: true},
		{name: "null 不是数组", raw: "null", wantErr: true},
		{name: "对象不是数组", raw: "{}", wantErr: true},
		{name: "字符串元素", raw: `["1"]`, wantErr: true},
		{name: "小数元素", raw: "[1.5]", wantErr: true},
		{name: "负数", raw: "[-1]", wantErr: true},
		{name: "超过365", raw: "[366]", wantErr: true},
		{name: "重复", raw: "[1,1]", wantErr: true},
		{name: "降序", raw: "[30,7,1]", wantErr: true},
		{name: "局部降序", raw: "[1,7,3]", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateDays(tc.raw)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateDays(%q) error = %v, wantErr = %v", tc.raw, err, tc.wantErr)
			}
		})
	}
}

// ValidateWebhook 空串表示未配置；非空仅接受 http(s) 前缀，避免把
// 其他协议或误填文本交给后续提醒发送器。
func TestValidateWebhook(t *testing.T) {
	cases := []struct {
		raw     string
		wantErr bool
	}{
		{raw: ""},
		{raw: "http://example.com/alert"},
		{raw: "https://example.com/alert"},
		{raw: "ftp://example.com/alert", wantErr: true},
		{raw: "example.com/alert", wantErr: true},
		{raw: " https://example.com/alert", wantErr: true},
		{raw: "HTTPS://example.com/alert", wantErr: true},
	}
	for _, tc := range cases {
		err := ValidateWebhook(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateWebhook(%q) error = %v, wantErr = %v", tc.raw, err, tc.wantErr)
		}
	}
}

// 用量阈值仅在 usage_threshold 类生效，边界为 1–10^7 元；其他事件
// 即便提交了阈值也必须落 0，防止扫描器误用无意义配置。
func TestRuleControlUsageThreshold(t *testing.T) {
	for _, threshold := range []int{1, 1000, 10000000} {
		control := RuleControl{
			Type:           models.TypeUsageThreshold,
			Days:           "[0]",
			UsageThreshold: threshold,
			Status:         models.RuleStatusEnabled,
		}
		got, err := control.ToModel()
		if err != nil {
			t.Fatalf("阈值 %d 应合法: %v", threshold, err)
		}
		if got.UsageThreshold != threshold {
			t.Errorf("阈值 %d 转换后 = %d", threshold, got.UsageThreshold)
		}
	}
	for _, threshold := range []int{-1, 0, 10000001} {
		control := RuleControl{
			Type:           models.TypeUsageThreshold,
			Days:           "[0]",
			UsageThreshold: threshold,
			Status:         models.RuleStatusEnabled,
		}
		if _, err := control.ToModel(); err == nil {
			t.Errorf("usage_threshold 阈值 %d 应被拒绝", threshold)
		}
	}

	control := RuleControl{
		Type:           models.TypeResourceExpire,
		Days:           "[1,7,30]",
		UsageThreshold: 999,
		Status:         models.RuleStatusEnabled,
	}
	got, err := control.ToModel()
	if err != nil {
		t.Fatalf("非用量类不应校验阈值: %v", err)
	}
	if got.UsageThreshold != 0 {
		t.Fatalf("非用量类阈值 = %d, want 0", got.UsageThreshold)
	}
}

// ToModel 只接受四种扫描器已实现的类型，避免拼错值落库后成为不可处理规则。
func TestRuleControlTypeWhitelist(t *testing.T) {
	for _, typeName := range []string{
		models.TypeResourceExpire,
		models.TypeUsageThreshold,
		models.TypeAkExpire,
		models.TypeAnnualFeeExpire,
	} {
		t.Run(typeName, func(t *testing.T) {
			control := RuleControl{Type: typeName, Days: "[1,7,30]", Status: models.RuleStatusEnabled}
			if typeName == models.TypeUsageThreshold {
				control.Days = "[0]"
				control.UsageThreshold = 1000
			}
			if _, err := control.ToModel(); err != nil {
				t.Fatalf("合法事件类型 %q 被拒绝: %v", typeName, err)
			}
		})
	}

	control := RuleControl{Type: "resource_expir", Days: "[1,7,30]", Status: models.RuleStatusEnabled}
	if _, err := control.ToModel(); err == nil || !strings.Contains(err.Error(), "事件类型不合法") {
		t.Fatalf("拼错的事件类型应返回明确错误, got %v", err)
	}
}

// ToModel 必须实际调用 Days/Webhook 校验，而不只是导出两个未被 CRUD
// 使用的辅助函数。
func TestRuleControlToModelValidatesDaysAndWebhook(t *testing.T) {
	cases := []struct {
		name    string
		days    string
		webhook string
	}{
		{name: "非法 Days", days: "[7,1]", webhook: "https://example.com/alert"},
		{name: "非法 Webhook", days: "[1,7]", webhook: "ftp://example.com/alert"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			control := RuleControl{
				Type:    models.TypeResourceExpire,
				Days:    tc.days,
				Webhook: tc.webhook,
				Status:  models.RuleStatusEnabled,
			}
			if _, err := control.ToModel(); err == nil {
				t.Fatal("非法配置通过了 ToModel")
			}
		})
	}
}

// 启停状态仅允许 1（启用）与 2（停用）：其余值（含缺省 0）一律拒绝，
// 防止拼错或漏传的 status 落库成不可解释的第三态（R4-0 移交项）。
func TestRuleControlStatusWhitelist(t *testing.T) {
	for _, status := range []int{models.RuleStatusEnabled, models.RuleStatusDisabled} {
		control := RuleControl{Type: models.TypeResourceExpire, Days: "[1,7,30]", Status: status}
		got, err := control.ToModel()
		if err != nil {
			t.Fatalf("status=%d 应合法: %v", status, err)
		}
		if got.Status != status {
			t.Errorf("status=%d 转换后 = %d", status, got.Status)
		}
	}
	for _, status := range []int{0, 3} {
		control := RuleControl{Type: models.TypeResourceExpire, Days: "[1,7,30]", Status: status}
		if _, err := control.ToModel(); err == nil || !strings.Contains(err.Error(), "启停状态仅允许") {
			t.Errorf("status=%d 应被拒绝并返回明确错误, got %v", status, err)
		}
	}
}
