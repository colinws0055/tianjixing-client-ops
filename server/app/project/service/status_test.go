package service

import (
	"testing"

	"tianjixing/client-ops/app/project/models"
)

// 4 个状态的全部有序组合（含自反）共 16 种：仅相邻前进的 3 种合法，其余 13 种拒绝。
func TestCanTransitAllCombinations(t *testing.T) {
	const (
		ip = models.StatusInProgress
		pd = models.StatusPendingDelivery
		dl = models.StatusDelivered
		mt = models.StatusMaintenance
	)
	legal := map[[2]string]bool{
		{ip, pd}: true,
		{pd, dl}: true,
		{dl, mt}: true,
	}
	states := []string{ip, pd, dl, mt}
	for _, from := range states {
		for _, to := range states {
			want := legal[[2]string{from, to}]
			if got := CanTransit(from, to); got != want {
				t.Errorf("CanTransit(%s, %s) = %v, want %v", from, to, got, want)
			}
		}
	}
}

func TestCanTransitRejectsSkipAndRollback(t *testing.T) {
	cases := []struct{ from, to string }{
		{models.StatusInProgress, models.StatusMaintenance}, // 跳跃
		{models.StatusMaintenance, models.StatusInProgress}, // 回退
		{models.StatusDelivered, models.StatusPendingDelivery},
		{models.StatusInProgress, models.StatusInProgress}, // 自反
		{"", models.StatusInProgress},                      // 未知起点
		{models.StatusInProgress, "未知"},                    // 未知终点
	}
	for _, c := range cases {
		if CanTransit(c.from, c.to) {
			t.Errorf("CanTransit(%q, %q) = true, want false", c.from, c.to)
		}
	}
}
