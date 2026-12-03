package aliyun

import (
	"testing"
	"time"
)

// TestParseEcsExpire 表驱动钉住 ECS ExpiredTime 解析（审查 K1）：
// 官方格式为 ISO8601 无秒（"yyyy-MM-ddTHH:mmZ"，如 2017-12-10T04:04Z），
// RFC3339 严格解析会拒绝它——此前实现让所有包年包月 ECS 的到期时间
// 静默落 NULL，而到期日是 F13 采集、R3 提醒的核心数据。
//
// 垃圾输入 case 的日志路径走全局 logger：仓库测试无 buffer 断言惯例
// （零先例），此处按「不 panic + nil」口径断言；解析失败分支的
// log.Errorf 在测试输出可见，即行为证据。
func TestParseEcsExpire(t *testing.T) {
	official := time.Date(2017, 12, 10, 4, 4, 0, 0, time.UTC)
	withSeconds := time.Date(2027, 3, 1, 16, 0, 30, 0, time.UTC)
	cases := []struct {
		name string
		in   string
		want *time.Time
	}{
		{"官方文档格式（无秒）必须解析成功", "2017-12-10T04:04Z", &official},
		{"RFC3339 带秒格式兜底成功", "2027-03-01T16:00:30Z", &withSeconds},
		{"按量付费远未来哨兵落 NULL", "2999-09-08T16:00Z", nil},
		{"空串落 NULL", "", nil},
		{"垃圾输入落 NULL 且不 panic", "not-a-time", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseEcsExpire(tc.in)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("parseEcsExpire(%q) = %v, want nil", tc.in, got)
				}
				return
			}
			if got == nil {
				t.Fatalf("parseEcsExpire(%q) = nil, want %v", tc.in, *tc.want)
			}
			if !got.Equal(*tc.want) {
				t.Fatalf("parseEcsExpire(%q) = %v, want %v", tc.in, got, *tc.want)
			}
		})
	}
}
