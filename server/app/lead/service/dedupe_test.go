package service

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
)

// openDedupeDB 打开独立的内存库并迁移线索与跟进记录表。
func openDedupeDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.Lead{}, &models.LeadFollowUp{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func seedLead(t *testing.T, db *gorm.DB, company, phone string) models.Lead {
	t.Helper()
	l := models.Lead{CompanyName: company, Phone: phone, Status: "新线索"}
	if err := db.Create(&l).Error; err != nil {
		t.Fatalf("seed lead: %v", err)
	}
	return l
}

func TestNormalizeAndSimilarity(t *testing.T) {
	if got := NormalizeCompanyName(" ACME (China) 有限公司 "); got != "acmechina有限公司" {
		t.Errorf("normalize = %q", got)
	}
	variants := [][2]string{
		{"ACME Co", "acme co"},
		{"北京远景科技有限公司", "北京远景科技有限公司（总部）"},
		{"甲公司", " 甲 公 司 "},
	}
	for _, v := range variants {
		if s := Similarity(v[0], v[1]); s < companySimilarityThreshold {
			t.Errorf("Similarity(%q,%q) = %.2f, want >= %.2f", v[0], v[1], s, companySimilarityThreshold)
		}
	}
	if s := Similarity("甲公司", "乙企业"); s >= companySimilarityThreshold {
		t.Errorf("Similarity of different names = %.2f, want < threshold", s)
	}
	if s := Similarity("完全相同", "完全相同"); s != 1 {
		t.Errorf("identical similarity = %v, want 1", s)
	}
	if s := Similarity("()", "（）"); s != 0 {
		t.Errorf("noise-only names similarity = %v, want 0", s)
	}
	if s := Similarity("()", "正常公司"); s != 0 {
		t.Errorf("noise-only vs normal similarity = %v, want 0", s)
	}
}

func TestNoiseOnlyCompanyNameDoesNotMatch(t *testing.T) {
	db := openDedupeDB(t, "TestNoiseOnlyCompanyNameDoesNotMatch")
	seedLead(t, db, "()", "13300000001")
	seedLead(t, db, "正常公司", "13300000002")
	got, _ := FindDuplicates(db, "（）", "13300000009", 0, nil)
	if len(got) != 0 {
		t.Errorf("「（）」 matched noise-only lead: %+v", got)
	}
	got, _ = FindDuplicates(db, "()", "13300000009", 0, nil)
	if len(got) != 0 {
		t.Errorf("「()」 matched noise-only or normal lead: %+v", got)
	}
	seedLead(t, db, "远景科技有限公司", "13300000003")
	got, _ = FindDuplicates(db, "远景科技有限公司（总部）", "13300000009", 0, nil)
	if len(got) != 1 {
		t.Errorf("正常同名公司应仍命中 = %+v", got)
	}
}

func TestLevenshtein(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"", "abc", 3},
		{"kitten", "sitting", 3},
		{"甲乙丙", "甲丙", 1},
	}
	for _, c := range cases {
		if got := levenshtein([]rune(c.a), []rune(c.b)); got != c.want {
			t.Errorf("levenshtein(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestFindDuplicates(t *testing.T) {
	db := openDedupeDB(t, "TestFindDuplicates")
	base := seedLead(t, db, "远景科技有限公司", "13800000001")
	seedLead(t, db, "无关企业", "13800000002")

	// 手机号精确命中
	got, err := FindDuplicates(db, "别的名字", "13800000001", 0, nil)
	if err != nil || len(got) != 1 || got[0].LeadId != base.LeadId {
		t.Fatalf("phone match = %+v, err %v", got, err)
	}
	// 公司名模糊命中（大小写、括号变体）
	got, _ = FindDuplicates(db, "远景科技有限公司（总部）", "13900000009", 0, nil)
	if len(got) != 1 || got[0].LeadId != base.LeadId {
		t.Errorf("company fuzzy match = %+v", got)
	}
	// 无命中
	got, _ = FindDuplicates(db, "完全陌生", "13900000009", 0, nil)
	if len(got) != 0 {
		t.Errorf("unexpected match = %+v", got)
	}
	// excludeId 排除自身
	got, _ = FindDuplicates(db, "远景科技有限公司", "13800000001", base.LeadId, nil)
	if len(got) != 0 {
		t.Errorf("excludeId not honored = %+v", got)
	}
}

func TestFindDuplicatesIgnoresSoftDeletedAndMerged(t *testing.T) {
	db := openDedupeDB(t, "TestFindDuplicatesIgnoresSoftDeletedAndMerged")
	deleted := seedLead(t, db, "软删公司", "13700000001")
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	merged := seedLead(t, db, "已合并公司", "13700000002")
	if err := db.Model(&merged).Update("status", LeadStatusMerged).Error; err != nil {
		t.Fatal(err)
	}
	got, _ := FindDuplicates(db, "软删公司", "13700000001", 0, nil)
	if len(got) != 0 {
		t.Errorf("soft-deleted row matched: %+v", got)
	}
	got, _ = FindDuplicates(db, "已合并公司", "13700000002", 0, nil)
	if len(got) != 0 {
		t.Errorf("merged row matched: %+v", got)
	}
}

func TestFindDuplicatesRespectsScope(t *testing.T) {
	db := openDedupeDB(t, "TestFindDuplicatesRespectsScope")
	inScope := seedLead(t, db, "本地乙企业", "13600000001")
	outScope := seedLead(t, db, "海外甲集团", "13600000002")
	if err := db.Model(&outScope).Update("create_by", 99).Error; err != nil {
		t.Fatal(err)
	}
	scope := func(q *gorm.DB) *gorm.DB { return q.Where("create_by = ?", 7) }
	if err := db.Model(&inScope).Update("create_by", 7).Error; err != nil {
		t.Fatal(err)
	}
	got, _ := FindDuplicates(db, "海外甲集团", "13600000002", 0, scope)
	if len(got) != 0 {
		t.Errorf("out-of-scope row participated in dedupe: %+v", got)
	}
	got, _ = FindDuplicates(db, "本地乙企业", "13600000001", 0, scope)
	if len(got) != 1 {
		t.Errorf("in-scope row not found: %+v", got)
	}
}

func TestMergeLeadsMovesFollowUps(t *testing.T) {
	db := openDedupeDB(t, "TestMergeLeadsMovesFollowUps")
	main := seedLead(t, db, "主线索公司", "13500000001")
	dup := seedLead(t, db, "重复线索公司", "13500000001")
	for i := 0; i < 3; i++ {
		if err := db.Create(&models.LeadFollowUp{LeadId: dup.LeadId, Content: fmt.Sprintf("跟进%d", i)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := MergeLeads(db, main.LeadId, dup.LeadId, 5, nil); err != nil {
		t.Fatalf("MergeLeads: %v", err)
	}
	var moved int64
	db.Model(&models.LeadFollowUp{}).Where("lead_id = ?", main.LeadId).Count(&moved)
	if moved != 3 {
		t.Errorf("follow-ups on main = %d, want 3", moved)
	}
	var left int64
	db.Model(&models.LeadFollowUp{}).Where("lead_id = ?", dup.LeadId).Count(&left)
	if left != 0 {
		t.Errorf("follow-ups left on dup = %d, want 0", left)
	}
	var d models.Lead
	db.First(&d, dup.LeadId)
	if d.Status != LeadStatusMerged || d.MergedInto != main.LeadId {
		t.Errorf("dup status = %q, mergedInto = %d", d.Status, d.MergedInto)
	}
	if d.DeletedAt != 0 {
		t.Errorf("dup must not be soft-deleted")
	}
}

func TestMergeLeadsRejections(t *testing.T) {
	db := openDedupeDB(t, "TestMergeLeadsRejections")
	a := seedLead(t, db, "甲", "13400000001")
	b := seedLead(t, db, "乙", "13400000002")
	c := seedLead(t, db, "丙", "13400000003")

	if err := MergeLeads(db, a.LeadId, a.LeadId, 1, nil); err == nil {
		t.Error("merging a lead into itself must be rejected")
	}
	if err := MergeLeads(db, a.LeadId, 9999, 1, nil); err == nil {
		t.Error("missing dup must be rejected")
	}
	if err := MergeLeads(db, 9999, b.LeadId, 1, nil); err == nil {
		t.Error("missing main must be rejected")
	}
	if err := MergeLeads(db, a.LeadId, b.LeadId, 1, nil); err != nil {
		t.Fatalf("first merge: %v", err)
	}
	if err := MergeLeads(db, c.LeadId, b.LeadId, 1, nil); err == nil {
		t.Error("re-merging an already merged lead must be rejected")
	}
	if err := MergeLeads(db, b.LeadId, c.LeadId, 1, nil); err == nil {
		t.Error("merged lead as main must be rejected")
	}
}

func TestApplyMergeGuardDetectsStateChange(t *testing.T) {
	db := openDedupeDB(t, "TestApplyMergeGuardDetectsStateChange")
	l := seedLead(t, db, "守卫公司", "13260000001")
	if err := db.Model(&l).Update("status", "跟进中").Error; err != nil {
		t.Fatal(err)
	}
	err := applyMergeGuard(db, l.LeadId, "新线索", map[string]any{"update_by": 1}, nil)
	if !errors.Is(err, ErrLeadStateChanged) {
		t.Fatalf("stale expected status: err = %v, want ErrLeadStateChanged", err)
	}
	if err := applyMergeGuard(db, l.LeadId, "跟进中", map[string]any{"update_by": 1}, nil); err != nil {
		t.Fatalf("matching expected status: %v", err)
	}
}

// TestMergeLeadsNoDoubleMigration 测的是前置检查（dup 已是「已合并」即被拒），守卫分支由 TestApplyMergeGuardDetectsStateChange 覆盖。
func TestMergeLeadsNoDoubleMigration(t *testing.T) {
	db := openDedupeDB(t, "TestMergeLeadsNoDoubleMigration")
	main := seedLead(t, db, "甲主", "13250000001")
	other := seedLead(t, db, "丙主", "13250000002")
	dup := seedLead(t, db, "乙重复", "13250000003")
	for i := 0; i < 2; i++ {
		if err := db.Create(&models.LeadFollowUp{LeadId: dup.LeadId, Content: "跟进"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := MergeLeads(db, main.LeadId, dup.LeadId, 1, nil); err != nil {
		t.Fatalf("first merge: %v", err)
	}
	// 模拟并发竞态失败的第二次合并：dup 已是「已合并」，应被拒绝且不得二次迁移。
	if err := MergeLeads(db, other.LeadId, dup.LeadId, 1, nil); err == nil {
		t.Fatal("second merge of the same dup must be rejected")
	}
	var onMain, onOther, onDup int64
	db.Model(&models.LeadFollowUp{}).Where("lead_id = ?", main.LeadId).Count(&onMain)
	db.Model(&models.LeadFollowUp{}).Where("lead_id = ?", other.LeadId).Count(&onOther)
	db.Model(&models.LeadFollowUp{}).Where("lead_id = ?", dup.LeadId).Count(&onDup)
	if onMain != 2 || onOther != 0 || onDup != 0 {
		t.Errorf("follow-ups main=%d other=%d dup=%d, want 2/0/0", onMain, onOther, onDup)
	}
	var d models.Lead
	db.First(&d, dup.LeadId)
	if d.MergedInto != main.LeadId {
		t.Errorf("dup MergedInto = %d, want %d (must not be overwritten)", d.MergedInto, main.LeadId)
	}
}

func TestMergeLeadsRespectsScope(t *testing.T) {
	db := openDedupeDB(t, "TestMergeLeadsRespectsScope")
	a := seedLead(t, db, "甲", "13300000001")
	b := seedLead(t, db, "乙", "13300000002")
	if err := db.Model(&b).Update("create_by", 99).Error; err != nil {
		t.Fatal(err)
	}
	scope := func(q *gorm.DB) *gorm.DB { return q.Where("create_by = ?", 0) }
	err := MergeLeads(db, a.LeadId, b.LeadId, 1, scope)
	if err == nil || !strings.Contains(err.Error(), "不存在或无权") {
		t.Errorf("out-of-scope dup err = %v, want 不存在或无权", err)
	}
}

func TestImportDedupeFiftyRows(t *testing.T) {
	db := openDedupeDB(t, "TestImportDedupeFiftyRows")
	existing := make([]models.Lead, 0, 10)
	for i := 0; i < 10; i++ {
		existing = append(existing, seedLead(t, db, fmt.Sprintf("老客户%02d有限公司", i), fmt.Sprintf("1380000%04d", i)))
	}

	rows := [][]string{header()}
	for i := 0; i < 50; i++ {
		k := i % 10
		company := existing[k].CompanyName
		if i%2 == 1 {
			company = " " + strings.ToUpper(company) + "（分部） "
		}
		rows = append(rows, []string{company, "联系人", existing[k].Phone, "展会", "高", ""})
	}
	result, err := ImportLeads(db, buildXlsx(t, rows), 3, nil)
	if err != nil {
		t.Fatalf("ImportLeads: %v", err)
	}
	if result.Total != 50 || result.Success != 50 || result.Failed != 0 {
		t.Fatalf("result = %+v, want 50 ok", result)
	}
	var count int64
	db.Model(&models.Lead{}).Count(&count)
	if count != 60 {
		t.Errorf("rows in table = %d, want 60 (duplicates must not block import)", count)
	}

	var newLeads []models.Lead
	if err := db.Where("lead_id > ?", existing[len(existing)-1].LeadId).Order("lead_id").Find(&newLeads).Error; err != nil {
		t.Fatal(err)
	}
	if len(newLeads) != 50 {
		t.Fatalf("new leads = %d, want 50", len(newLeads))
	}
	hits := make(map[int][]ImportDuplicate)
	for _, d := range result.Duplicates {
		hits[d.Row] = append(hits[d.Row], d)
		if d.DupLeadId == 0 || d.DupLeadId != newLeads[d.Row-2].LeadId {
			t.Errorf("row %d DupLeadId = %d, want %d", d.Row, d.DupLeadId, newLeads[d.Row-2].LeadId)
		}
	}
	for i := 0; i < 50; i++ {
		row := i + 2
		k := i % 10
		if len(hits[row]) == 0 {
			t.Errorf("row %d has no duplicates", row)
			continue
		}
		found := false
		for _, d := range hits[row] {
			if d.LeadId == existing[k].LeadId {
				found = true
				if d.Reason == "" {
					t.Errorf("row %d duplicate has empty reason", row)
				}
			}
		}
		if !found {
			t.Errorf("row %d does not point to existing lead %d", row, existing[k].LeadId)
		}
	}
}

func TestImportDedupeRowWithoutMatchHasNoDuplicates(t *testing.T) {
	db := openDedupeDB(t, "TestImportDedupeRowWithoutMatchHasNoDuplicates")
	seedLead(t, db, "已有公司", "13200000001")
	rows := [][]string{header(), {"全新公司", "张三", "13200000009", "官网", "高", ""}}
	result, err := ImportLeads(db, buildXlsx(t, rows), 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Duplicates) != 0 || result.Success != 1 {
		t.Errorf("result = %+v, want no duplicates and 1 success", result)
	}
}
