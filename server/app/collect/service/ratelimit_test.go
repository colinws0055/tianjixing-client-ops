package service

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock 可手动推进的时钟，用于固定窗口限速的窗口翻页测试。
type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

// 钉子组 3：每 IP 每分钟 10 次，第 11 次拒绝；推进 60 秒后恢复。
func TestLimiterAllowsTenPerMinuteThenRejects(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)}
	l := NewFixedWindowLimiter(PerIPMinuteLimit, clock.Now)

	for i := 1; i <= PerIPMinuteLimit; i++ {
		if !l.Allow("1.2.3.4") {
			t.Fatalf("第 %d 次应放行", i)
		}
	}
	if l.Allow("1.2.3.4") {
		t.Fatal("第 11 次应被限速拒绝")
	}
	// 不同 IP 独立计数
	if !l.Allow("5.6.7.8") {
		t.Fatal("不同 IP 应独立计数")
	}
	// 推进 60 秒：窗口翻页，恢复放行
	clock.now = clock.now.Add(time.Minute)
	if !l.Allow("1.2.3.4") {
		t.Fatal("窗口推进 60 秒后应恢复放行")
	}
}

// 限速器并发安全：互斥锁下并发放行次数不超过上限。
func TestLimiterConcurrentAllowsNeverExceedLimit(t *testing.T) {
	clock := &fakeClock{now: time.Now()}
	l := NewFixedWindowLimiter(PerIPMinuteLimit, clock.Now)

	var allowed int64
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Allow("1.2.3.4") {
				atomic.AddInt64(&allowed, 1)
			}
		}()
	}
	wg.Wait()
	if allowed > PerIPMinuteLimit {
		t.Fatalf("并发放行 %d 次，超过上限 %d", allowed, PerIPMinuteLimit)
	}
	if allowed == 0 {
		t.Fatal("并发放行 0 次，计数器没有工作")
	}
}
