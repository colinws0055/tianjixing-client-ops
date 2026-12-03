package dto

import (
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/utils/tests"
)

// ClampPageSize 边界：上限内原样返回，越界取 MaxPageSize。
func TestClampPageSize(t *testing.T) {
	cases := []struct {
		name     string
		pageSize int
		want     int
	}{
		{"GetPageSize 兜底的默认值原样返回", 10, 10},
		{"等于上限原样返回", MaxPageSize, MaxPageSize},
		{"超过上限取上限", MaxPageSize + 1, MaxPageSize},
		{"前端全量拉取传 1000 时取上限", 1000, MaxPageSize},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ClampPageSize(c.pageSize); got != c.want {
				t.Errorf("ClampPageSize(%d) = %d, want %d", c.pageSize, got, c.want)
			}
		})
	}
}

// Paginate 读取分页参数时统一应用上限：请求 1000 条时实际 LIMIT 为 MaxPageSize。
// 用 DryRun 空会话直接应用 scope 闭包，检查落进 LIMIT 子句的值，不触库。
func TestPaginateClampsPageSize(t *testing.T) {
	db, err := gorm.Open(tests.DummyDialector{}, &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatalf("open dummy db: %v", err)
	}

	assertLimit := func(t *testing.T, tx *gorm.DB, wantLimit, wantOffset int) {
		t.Helper()
		lim, ok := tx.Statement.Clauses["LIMIT"].Expression.(clause.Limit)
		if !ok {
			t.Fatal("LIMIT 子句缺失")
		}
		if lim.Limit == nil || *lim.Limit != wantLimit {
			t.Errorf("LIMIT = %v, want %d", lim.Limit, wantLimit)
		}
		if lim.Offset != wantOffset {
			t.Errorf("OFFSET = %d, want %d", lim.Offset, wantOffset)
		}
	}

	t.Run("越界请求收敛到上限", func(t *testing.T) {
		assertLimit(t, Paginate(1000, 1)(db), MaxPageSize, 0)
	})
	t.Run("上限内请求不受影响", func(t *testing.T) {
		assertLimit(t, Paginate(20, 3)(db), 20, 40)
	})
}
