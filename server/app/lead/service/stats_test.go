package service

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
)

// seedStat 插入一条线索，指定来源、状态与创建时间（CreatedAt 非零时 gorm 保留该值）。
func seedStat(t *testing.T, db *gorm.DB, source, status string, created time.Time) models.Lead {
	t.Helper()
	l := models.Lead{CompanyName: "公司", Phone: "13800000000", Source: source, Status: status}
	l.CreatedAt = created
	if err := db.Create(&l).Error; err != nil {
		t.Fatalf("seed lead: %v", err)
	}
	return l
}

func findStat(t *testing.T, stats []SourceStat, source string) SourceStat {
	t.Helper()
	for _, s := range stats {
		if s.Source == source {
			return s
		}
	}
	t.Fatalf("source %q not in result: %+v", source, stats)
	return SourceStat{}
}

var statsBase = time.Date(2026, 11, 10, 9, 0, 0, 0, time.Local)

func TestStatsBySourceAggregatesAndSorts(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceAggregatesAndSorts")
	seedStat(t, db, "展会", "新线索", statsBase)
	seedStat(t, db, "展会", "新线索", statsBase)
	seedStat(t, db, "官网", "已转化", statsBase)
	seedStat(t, db, "官网", "新线索", statsBase)
	seedStat(t, db, "官网", "新线索", statsBase)

	stats, err := StatsBySource(db, nil, nil, nil)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	if len(stats) != 2 {
		t.Fatalf("want 2 groups, got %+v", stats)
	}
	if stats[0].Source != "官网" {
		t.Errorf("官网 should sort first by total, got %+v", stats)
	}
	web := findStat(t, stats, "官网")
	if web.Total != 3 || web.Converted != 1 || web.Rate != 0.33 {
		t.Errorf("官网 = %+v, want {3,1,0.33}", web)
	}
	show := findStat(t, stats, "展会")
	if show.Total != 2 || show.Converted != 0 || show.Rate != 0 {
		t.Errorf("展会 = %+v, want {2,0,0}", show)
	}
}

func TestStatsBySourceBlankSourceIsUnlabeled(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceBlankSourceIsUnlabeled")
	seedStat(t, db, "", "已转化", statsBase)
	seedStat(t, db, "", "新线索", statsBase)

	stats, err := StatsBySource(db, nil, nil, nil)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	un := findStat(t, stats, UnlabeledSource)
	if un.Total != 2 || un.Converted != 1 || un.Rate != 0.5 {
		t.Errorf("未标注 = %+v, want {2,1,0.5}", un)
	}
}

func TestStatsBySourceRoundsRateToTwoDecimals(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceRoundsRateToTwoDecimals")
	seedStat(t, db, "渠道A", "已转化", statsBase)
	seedStat(t, db, "渠道A", "新线索", statsBase)
	seedStat(t, db, "渠道A", "新线索", statsBase)

	stats, err := StatsBySource(db, nil, nil, nil)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	if got := findStat(t, stats, "渠道A").Rate; got != 0.33 {
		t.Errorf("1/3 rate = %v, want 0.33", got)
	}
}

func TestStatsBySourceDateRangeExcludesOutside(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceDateRangeExcludesOutside")
	seedStat(t, db, "官网", "已转化", time.Date(2026, 11, 9, 23, 0, 0, 0, time.Local))
	seedStat(t, db, "官网", "新线索", time.Date(2026, 11, 10, 9, 0, 0, 0, time.Local))
	seedStat(t, db, "官网", "新线索", time.Date(2026, 11, 11, 18, 0, 0, 0, time.Local))
	seedStat(t, db, "官网", "新线索", time.Date(2026, 11, 12, 0, 0, 0, 0, time.Local))

	start := time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 11, 12, 0, 0, 0, 0, time.Local)
	stats, err := StatsBySource(db, &start, &end, nil)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	web := findStat(t, stats, "官网")
	if web.Total != 2 || web.Converted != 0 {
		t.Errorf("range [11-10,11-12) 官网 = %+v, want {2,0}", web)
	}
}

func TestStatsBySourceExcludesSoftDeleted(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceExcludesSoftDeleted")
	seedStat(t, db, "官网", "新线索", statsBase)
	gone := seedStat(t, db, "官网", "已转化", statsBase)
	if err := db.Model(&models.Lead{}).Where("lead_id = ?", gone.LeadId).
		Update("deleted_at", time.Now().UnixMilli()).Error; err != nil {
		t.Fatalf("soft delete: %v", err)
	}

	stats, err := StatsBySource(db, nil, nil, nil)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	web := findStat(t, stats, "官网")
	if web.Total != 1 || web.Converted != 0 {
		t.Errorf("软删行应不计入，官网 = %+v, want {1,0}", web)
	}
}

func TestStatsBySourceExcludesMerged(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceExcludesMerged")
	seedStat(t, db, "官网", "新线索", statsBase)
	seedStat(t, db, "官网", LeadStatusMerged, statsBase)
	seedStat(t, db, "官网", LeadStatusConverted, statsBase)

	stats, err := StatsBySource(db, nil, nil, nil)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	web := findStat(t, stats, "官网")
	if web.Total != 2 || web.Converted != 1 || web.Rate != 0.5 {
		t.Errorf("已合并行应不计入，官网 = %+v, want {2,1,0.5}", web)
	}
}

func TestStatsBySourceRespectsScope(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceRespectsScope")
	mine := models.Lead{CompanyName: "甲的线索", Phone: "13800000001", Source: "官网", Status: LeadStatusConverted}
	mine.CreateBy = 1
	if err := db.Create(&mine).Error; err != nil {
		t.Fatalf("seed lead: %v", err)
	}
	others := models.Lead{CompanyName: "乙的线索", Phone: "13800000002", Source: "官网", Status: "新线索"}
	others.CreateBy = 2
	if err := db.Create(&others).Error; err != nil {
		t.Fatalf("seed lead: %v", err)
	}

	onlyMine := func(q *gorm.DB) *gorm.DB { return q.Where("create_by = ?", 1) }
	stats, err := StatsBySource(db, nil, nil, onlyMine)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	web := findStat(t, stats, "官网")
	if web.Total != 1 || web.Converted != 1 || web.Rate != 1 {
		t.Errorf("scope 内仅甲的线索应计入，官网 = %+v, want {1,1,1}", web)
	}
}

func TestStatsBySourceEmptyDB(t *testing.T) {
	db := openDedupeDB(t, "TestStatsBySourceEmptyDB")
	stats, err := StatsBySource(db, nil, nil, nil)
	if err != nil {
		t.Fatalf("StatsBySource: %v", err)
	}
	if len(stats) != 0 {
		t.Errorf("空库应返回空数组，got %+v", stats)
	}
}
