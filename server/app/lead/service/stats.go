package service

import (
	"math"
	"sort"
	"time"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
)

// UnlabeledSource 来源渠道为空的线索所归入的分组名。
const UnlabeledSource = "未标注"

// SourceStat 单个来源渠道的统计。Rate 为转化率，0~1 的比例（前端展示时再乘 100），保留 2 位小数。
type SourceStat struct {
	Source    string  `json:"source"`
	Total     int     `json:"total"`
	Converted int     `json:"converted"`
	Rate      float64 `json:"rate"`
}

// StatsBySource 按来源渠道统计线索量与转化率，按线索量降序返回。
//
// 线索数为本渠道未软删、非「已合并」的线索行数（已合并为归档重复，计入会使同一公司被统计两次，与查重口径一致）；转化数为状态为「已转化」的行数。
// 转化以 lead 状态为准，不跨模块 join customer 表；R1-5 的转化接口同时写 lead 状态与 customer.FromLeadId，两者应一致。
// 渠道为空的行归入「未标注」组。start/end 为可选的 lead.CreatedAt 半开区间 [start, end) 边界，传 nil 不限制；
// scope 为调用方的数据权限过滤，范围外线索不计入统计。
func StatsBySource(db *gorm.DB, start, end *time.Time, scope func(*gorm.DB) *gorm.DB) ([]SourceStat, error) {
	q := db.Model(&models.Lead{}).Where("deleted_at = 0 AND status <> ?", LeadStatusMerged)
	if scope != nil {
		q = q.Scopes(scope)
	}
	if start != nil {
		q = q.Where("created_at >= ?", *start)
	}
	if end != nil {
		q = q.Where("created_at < ?", *end)
	}
	var rows []models.Lead
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}

	agg := make(map[string]*SourceStat)
	order := make([]string, 0)
	for _, r := range rows {
		name := r.Source
		if name == "" {
			name = UnlabeledSource
		}
		s, ok := agg[name]
		if !ok {
			s = &SourceStat{Source: name}
			agg[name] = s
			order = append(order, name)
		}
		s.Total++
		if r.Status == LeadStatusConverted {
			s.Converted++
		}
	}

	out := make([]SourceStat, 0, len(order))
	for _, name := range order {
		s := agg[name]
		s.Rate = math.Round(float64(s.Converted)/float64(s.Total)*100) / 100
		out = append(out, *s)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Total > out[j].Total })
	return out, nil
}
