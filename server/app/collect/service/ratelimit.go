package service

import (
	"sync"
	"time"
)

// PerIPMinuteLimit 每 IP 每分钟验码尝试上限（PRD §6.2：≤10 次）。
// 约束的是凭码尝试（防爆破语义），只套在 /verify 上。
const PerIPMinuteLimit = 10

// UploadPerIPMinuteLimit 每 IP 每分钟上传上限（最终审查修复 2）。
// 与验码分开的防滥用兜底：已持有效凭码的合法上传不该挤占验码爆破
// 配额——此前 verify+upload 共享 10 次/分窗口，客户打开页面（自动
// verify 1 次）后连传第 8~9 个文件即 429，NAT 后多客户共享公网 IP
// 更早触发。30 次/分足够正常收集（清单项 ≤ 20、含重传），又给滥用
// 留了硬顶。PRD §6.2 的「每 IP 每分钟 ≤10 次」指验码尝试，不随本
// 常量变化。
const UploadPerIPMinuteLimit = 30

// rateWindow 一个 key 的固定窗口计数。
type rateWindow struct {
	count int
	start time.Time
}

// FixedWindowLimiter 内存固定窗口限速器：按 key（客户端 IP）每分钟计数，
// 超限拒绝。时钟可注入（测试推进窗口翻页），互斥锁保证并发安全。
//
// 单机部署、内部工具规模（客户 ≤200），内存计数足够；多实例部署时各进程
// 独立计数，限速阈值按实例数放大，届时再换集中式存储。
type FixedWindowLimiter struct {
	mu      sync.Mutex
	limit   int
	now     func() time.Time
	windows map[string]*rateWindow
}

// NewFixedWindowLimiter 建一个限速器；now 为 nil 时用真实时钟。
func NewFixedWindowLimiter(limit int, now func() time.Time) *FixedWindowLimiter {
	if now == nil {
		now = time.Now
	}
	return &FixedWindowLimiter{
		limit:   limit,
		now:     now,
		windows: make(map[string]*rateWindow),
	}
}

// Allow 记录一次访问并返回是否放行。
//
// 窗口按该 key 首次访问时刻起算 60 秒固定窗口；窗口过期后原地重置重新
// 计数。map 条目只增不减：每分钟至多新增几十个 key（每 IP 一条），
// 单机进程生命周期内的量级可接受，不值得为它加清扫器。
func (l *FixedWindowLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.windows[key]
	if !ok || now.Sub(w.start) >= time.Minute {
		l.windows[key] = &rateWindow{count: 1, start: now}
		return true
	}
	if w.count >= l.limit {
		return false
	}
	w.count++
	return true
}
