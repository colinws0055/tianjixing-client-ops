package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
)

// LeadStatusMerged 已合并：被并入其他线索的归档线索，不参与查重。
const LeadStatusMerged = "已合并"

// LeadStatusConverted 已转化：线索已生成客户，转化接口同时写入线索状态与客户来源。
const LeadStatusConverted = "已转化"

// companySimilarityThreshold 公司名相似度达到该值即视为重复。
const companySimilarityThreshold = 0.8

// companyNoise 归一化时剔除的括号与标点等噪音字符。
const companyNoise = "()（）[]【】{}<>《》「」『』·-_—.,，。、'\"“”"

// ErrLeadStateChanged 合并时线索状态已被并发改动（已被合并或并入），需刷新后重试。
var ErrLeadStateChanged = errors.New("线索状态已变化，请刷新后重试")

// LeadDuplicate 查重命中的既有线索。
type LeadDuplicate struct {
	LeadId      int    `json:"leadId"`
	CompanyName string `json:"companyName"`
	Phone       string `json:"phone"`
	Reason      string `json:"reason"`
}

// ImportDuplicate 导入时某一行命中的既有线索。
type ImportDuplicate struct {
	Row       int `json:"row"`
	DupLeadId int `json:"dupLeadId"` // 本批新入库行的线索 ID
	LeadDuplicate
}

// NormalizeCompanyName 归一化公司名：转小写，去掉空白与括号等噪音字符。
func NormalizeCompanyName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) || strings.ContainsRune(companyNoise, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Similarity 返回两个公司名的相似度（0~1）：归一化后相等为 1，否则 1 - 编辑距离 / 较长串长度。
// 任一串归一化后为空（仅含括号等噪音，如 "()"）时返回 0，避免不相关的噪音名互判为相同。
func Similarity(a, b string) float64 {
	x := []rune(NormalizeCompanyName(a))
	y := []rune(NormalizeCompanyName(b))
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	if string(x) == string(y) {
		return 1
	}
	n := max(len(x), len(y))
	return 1 - float64(levenshtein(x, y))/float64(n)
}

// levenshtein 计算两个字符串的编辑距离（滚动数组实现）。
func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// matchDuplicate 判断既有线索 c 与待入库的 (公司名, 手机号) 是否重复，重复时返回相似原因，否则返回空串。
func matchDuplicate(c models.Lead, companyName, phone string) string {
	var parts []string
	if phone != "" && c.Phone == phone {
		parts = append(parts, "手机号相同")
	}
	if companyName != "" && c.CompanyName != "" {
		sim := Similarity(companyName, c.CompanyName)
		if sim >= companySimilarityThreshold {
			if sim == 1 {
				parts = append(parts, "公司名相同")
			} else {
				parts = append(parts, fmt.Sprintf("公司名相似（%.0f%%）", sim*100))
			}
		}
	}
	return strings.Join(parts, "；")
}

// FindDuplicates 查找与 (公司名, 手机号) 重复的既有线索。
// 只看未合并、未软删的行；scope 为调用方的数据权限过滤，范围外线索不参与查重；excludeId>0 时排除自身。
func FindDuplicates(db *gorm.DB, companyName, phone string, excludeId int, scope func(*gorm.DB) *gorm.DB) ([]models.Lead, error) {
	companyName = strings.TrimSpace(companyName)
	phone = strings.TrimSpace(phone)
	if companyName == "" && phone == "" {
		return nil, nil
	}
	q := db.Model(&models.Lead{}).Where("merged_into = 0 AND status <> ?", LeadStatusMerged)
	if excludeId > 0 {
		q = q.Where("lead_id <> ?", excludeId)
	}
	if scope != nil {
		q = q.Scopes(scope)
	}
	var pool []models.Lead
	if err := q.Find(&pool).Error; err != nil {
		return nil, err
	}
	var out []models.Lead
	for _, c := range pool {
		if matchDuplicate(c, companyName, phone) != "" {
			out = append(out, c)
		}
	}
	return out, nil
}

// DescribeDuplicates 把命中的线索转为回执结构，附带相似原因。
func DescribeDuplicates(cands []models.Lead, companyName, phone string) []LeadDuplicate {
	out := make([]LeadDuplicate, 0, len(cands))
	for _, c := range cands {
		out = append(out, LeadDuplicate{
			LeadId:      c.LeadId,
			CompanyName: c.CompanyName,
			Phone:       c.Phone,
			Reason:      matchDuplicate(c, strings.TrimSpace(companyName), strings.TrimSpace(phone)),
		})
	}
	return out
}

// MergeLeads 把 dup 并入 main：dup 的跟进记录全部改挂到 main，dup 置为「已合并」并记录 MergedInto，不软删。
// main 与 dup 都必须在 scope 范围内；已合并的线索不能再作为主线索或被重复合并。
func MergeLeads(db *gorm.DB, mainId, dupId, operatorId int, scope func(*gorm.DB) *gorm.DB) error {
	if mainId <= 0 || dupId <= 0 {
		return errors.New("合并参数不完整")
	}
	if mainId == dupId {
		return errors.New("不能将线索合并到自身")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var main, dup models.Lead
		if err := loadLeadInScope(tx, mainId, scope, &main); err != nil {
			return err
		}
		if err := loadLeadInScope(tx, dupId, scope, &dup); err != nil {
			return err
		}
		if main.Status == LeadStatusMerged || main.MergedInto != 0 {
			return errors.New("主线索已被合并，不能作为合并目标")
		}
		if dup.Status == LeadStatusMerged || dup.MergedInto != 0 {
			return errors.New("该线索已被合并，不能重复合并")
		}
		// 条件更新作为并发守卫：读取与校验之间若被他人合并或并入，RowsAffected 为 0。
		claims := []mergeClaim{
			{id: dupId, expect: dup.Status, updates: map[string]any{
				"status":      LeadStatusMerged,
				"merged_into": mainId,
				"update_by":   operatorId,
			}},
			// main 的 update_by 写入是有意为之：合并迁入了跟进记录，主线索被修改，记下操作人。
			{id: mainId, expect: main.Status, updates: map[string]any{"update_by": operatorId}},
		}
		// 两道守卫按 lead_id 升序加锁，反向并发（A 并入 B 与 B 并入 A）不会成环死锁。
		sort.Slice(claims, func(i, j int) bool { return claims[i].id < claims[j].id })
		for _, c := range claims {
			if err := applyMergeGuard(tx, c.id, c.expect, c.updates, scope); err != nil {
				return err
			}
		}
		return tx.Model(&models.LeadFollowUp{}).Where("lead_id = ?", dupId).
			Update("lead_id", mainId).Error
	})
}

// mergeClaim 合并中需要占住的一行：expect 为读取时的状态，守卫按它做条件更新。
type mergeClaim struct {
	id      int
	expect  string
	updates map[string]any
}

// applyMergeGuard 以「线索仍为 expect 状态且未被并入」为条件执行更新，RowsAffected 为 0 即并发改动，返回 ErrLeadStateChanged。
func applyMergeGuard(tx *gorm.DB, leadId int, expect string, updates map[string]any, scope func(*gorm.DB) *gorm.DB) error {
	res := withScope(tx.Model(&models.Lead{}), scope).
		Where("lead_id = ? AND status = ? AND merged_into = 0", leadId, expect).
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLeadStateChanged
	}
	return nil
}

// withScope 套用数据权限过滤；scope 为 nil 时不过滤。
func withScope(q *gorm.DB, scope func(*gorm.DB) *gorm.DB) *gorm.DB {
	if scope == nil {
		return q
	}
	return q.Scopes(scope)
}

// loadLeadInScope 按主键读取线索，并套用数据权限；范围外与不存在统一报「不存在或无权」。
func loadLeadInScope(db *gorm.DB, id int, scope func(*gorm.DB) *gorm.DB, dst *models.Lead) error {
	q := withScope(db.Model(&models.Lead{}).Where("lead_id = ?", id), scope)
	err := q.First(dst).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("线索 %d 不存在或无权操作", id)
	}
	return err
}
