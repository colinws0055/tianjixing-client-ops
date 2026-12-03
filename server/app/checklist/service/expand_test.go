package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/checklist/models"
	uploadmodels "tianjixing/client-ops/app/upload/models"
)

// names 取出清单项的项名，便于断言顺序与内容。
func names(items []models.ChecklistItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ItemName)
	}
	return out
}

// formTemplateNames 返回某形态在默认模板种子中的全部项名（按模板顺序）。
func formTemplateNames(form string) []string {
	var out []string
	for _, t := range models.DefaultTemplateSeeds {
		if t.Form == form {
			out = append(out, t.ItemName)
		}
	}
	return out
}

func assertNames(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d\n got: %v\nwant: %v", len(got), len(want), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// openChecklistDB 打开独立的内存库并迁移清单两张表与 material_file
// （素材表由 R2-3 建：归档与连带清理都围绕它工作，作为共享夹具一并迁移）。
// 模板数据由各用例自行灌入。
func openChecklistDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.ChecklistTemplateItem{}, &models.ChecklistItem{}, &uploadmodels.MaterialFile{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// seedTemplates 把模板项写入 checklist_template_item。先 copy 再 Create：
// GORM 会把自增主键回写到切片元素，不能把包级全局种子直接交给它。
func seedTemplates(t *testing.T, db *gorm.DB, items []models.ChecklistTemplateItem) {
	t.Helper()
	if len(items) == 0 {
		return
	}
	cp := append([]models.ChecklistTemplateItem{}, items...)
	if err := db.Create(&cp).Error; err != nil {
		t.Fatalf("seed templates: %v", err)
	}
}

// seedDefaultTemplates 灌入 PRD 附录 A 的默认模板。
func seedDefaultTemplates(t *testing.T, db *gorm.DB) {
	t.Helper()
	seedTemplates(t, db, models.DefaultTemplateSeeds)
}

// TestExpandReadsTemplateTable Expand 读 checklist_template_item 表而非硬编码种子：
// 库里是自定义项时，展开结果就是这些项（按 Sort 排序），与 DefaultTemplateSeeds 无关。
func TestExpandReadsTemplateTable(t *testing.T) {
	db := openChecklistDB(t, "TestExpandReadsTemplateTable")
	seedTemplates(t, db, []models.ChecklistTemplateItem{
		{Form: models.FormWeb, ItemName: "自定义项甲", Sort: 2},
		{Form: models.FormWeb, ItemName: "自定义项乙", Sort: 1},
	})
	got, err := Expand(db, []string{models.FormWeb})
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	assertNames(t, names(got), []string{"自定义项乙", "自定义项甲"})
}

func TestExpandSingleFormReturnsAllTemplateItems(t *testing.T) {
	db := openChecklistDB(t, "TestExpandSingleFormReturnsAllTemplateItems")
	seedDefaultTemplates(t, db)
	for _, form := range models.FormOrder {
		got, err := Expand(db, []string{form})
		if err != nil {
			t.Fatalf("Expand(%s): %v", form, err)
		}
		assertNames(t, names(got), formTemplateNames(form))
	}
}

func TestExpandTwoFormsUnionWithoutDuplicates(t *testing.T) {
	// web 与 miniapp 的模板项不同名，并集即两者之和，且无重复。
	db := openChecklistDB(t, "TestExpandTwoFormsUnionWithoutDuplicates")
	seedDefaultTemplates(t, db)
	got, err := Expand(db, []string{models.FormWeb, models.FormMiniapp})
	if err != nil {
		t.Fatal(err)
	}
	want := append(formTemplateNames(models.FormWeb), formTemplateNames(models.FormMiniapp)...)
	assertNames(t, names(got), want)
}

func TestExpandSharedNameAppearsOnce(t *testing.T) {
	// 防御性测试：模板表里出现同名项时只保留一次，且保留先出现的形态。
	db := openChecklistDB(t, "TestExpandSharedNameAppearsOnce")
	seedDefaultTemplates(t, db)
	seedTemplates(t, db, []models.ChecklistTemplateItem{
		{Form: models.FormMiniapp, ItemName: "域名（及实名信息）", Sort: 99},
	})
	got, err := Expand(db, []string{models.FormWeb, models.FormMiniapp})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, it := range got {
		if it.ItemName == "域名（及实名信息）" {
			count++
			if it.Form != models.FormWeb {
				t.Errorf("shared item form = %q, want %q", it.Form, models.FormWeb)
			}
		}
	}
	if count != 1 {
		t.Errorf("shared item appears %d times, want 1", count)
	}
}

func TestExpandThreeFormsUnion(t *testing.T) {
	db := openChecklistDB(t, "TestExpandThreeFormsUnion")
	seedDefaultTemplates(t, db)
	got, err := Expand(db, []string{models.FormCloud, models.FormWeb, models.FormMiniapp})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, f := range models.FormOrder {
		want = append(want, formTemplateNames(f)...)
	}
	assertNames(t, names(got), want)

	// 排序值从 1 连续递增。
	for i, it := range got {
		if it.Sort != i+1 {
			t.Errorf("item %d sort = %d, want %d", i, it.Sort, i+1)
		}
	}
}

func TestExpandEmptyFormsReturnsEmpty(t *testing.T) {
	db := openChecklistDB(t, "TestExpandEmptyFormsReturnsEmpty")
	seedDefaultTemplates(t, db)
	cases := []struct {
		name  string
		forms []string
	}{
		{"nil", nil},
		{"empty", []string{}},
		{"unknown", []string{"unknown"}},
	}
	for _, c := range cases {
		got, err := Expand(db, c.forms)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got) != 0 {
			t.Errorf("Expand(%s) = %v, want empty", c.name, names(got))
		}
	}
}

func countByProject(t *testing.T, db *gorm.DB, projectId int) int64 {
	t.Helper()
	var n int64
	if err := db.Model(&models.ChecklistItem{}).Where("project_id = ?", projectId).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestGenerateForProjectWritesExpandedItems(t *testing.T) {
	db := openChecklistDB(t, "TestGenerateForProjectWritesExpandedItems")
	seedDefaultTemplates(t, db)
	if _, err := GenerateForProject(db, 1, []string{models.FormWeb, models.FormCloud}); err != nil {
		t.Fatalf("GenerateForProject: %v", err)
	}
	want := len(formTemplateNames(models.FormWeb)) + len(formTemplateNames(models.FormCloud))
	if n := countByProject(t, db, 1); n != int64(want) {
		t.Errorf("rows = %d, want %d", n, want)
	}
}

func TestGenerateForProjectIsIdempotentByReplacement(t *testing.T) {
	// 清旧插新：同一项目重复调用，行数保持不变，不产生重复行。
	db := openChecklistDB(t, "TestGenerateForProjectIsIdempotentByReplacement")
	seedDefaultTemplates(t, db)
	forms := []string{models.FormWeb, models.FormMiniapp}
	for i := 0; i < 3; i++ {
		if _, err := GenerateForProject(db, 7, forms); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	want := len(formTemplateNames(models.FormWeb)) + len(formTemplateNames(models.FormMiniapp))
	if n := countByProject(t, db, 7); n != int64(want) {
		t.Errorf("after 3 calls rows = %d, want %d", n, want)
	}
}

func TestGenerateForProjectReplacesOldFormsAndKeepsOtherProjects(t *testing.T) {
	db := openChecklistDB(t, "TestGenerateForProjectReplacesOldFormsAndKeepsOtherProjects")
	seedDefaultTemplates(t, db)
	if _, err := GenerateForProject(db, 1, []string{models.FormWeb, models.FormMiniapp}); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateForProject(db, 2, []string{models.FormCloud}); err != nil {
		t.Fatal(err)
	}
	// 项目 1 改为仅 cloud：旧的 web/miniapp 项应被清除。
	if _, err := GenerateForProject(db, 1, []string{models.FormCloud}); err != nil {
		t.Fatal(err)
	}
	if n := countByProject(t, db, 1); n != int64(len(formTemplateNames(models.FormCloud))) {
		t.Errorf("project 1 rows = %d, want only cloud items", n)
	}
	if n := countByProject(t, db, 2); n != int64(len(formTemplateNames(models.FormCloud))) {
		t.Errorf("project 2 rows = %d, want untouched", n)
	}
}

func TestGenerateForProjectEmptyFormsClearsProject(t *testing.T) {
	db := openChecklistDB(t, "TestGenerateForProjectEmptyFormsClearsProject")
	seedDefaultTemplates(t, db)
	if _, err := GenerateForProject(db, 3, []string{models.FormWeb}); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateForProject(db, 3, nil); err != nil {
		t.Fatalf("empty forms: %v", err)
	}
	if n := countByProject(t, db, 3); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

// TestTemplateEditDoesNotAffectGenerated 模板与生成物解耦：
// 项目 A 按模板 T 生成清单后修改 T，A 的 checklist_item 不变，新项目 B 用新模板。
func TestTemplateEditDoesNotAffectGenerated(t *testing.T) {
	db := openChecklistDB(t, "TestTemplateEditDoesNotAffectGenerated")
	seedDefaultTemplates(t, db)

	// 项目 A 按当前模板生成。
	if _, err := GenerateForProject(db, 1, []string{models.FormWeb}); err != nil {
		t.Fatalf("generate for A: %v", err)
	}
	var before []models.ChecklistItem
	if err := db.Where("project_id = ?", 1).Order("sort asc").Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	if len(before) == 0 {
		t.Fatal("项目 A 应已生成清单项")
	}

	// 修改模板：把 web 形态的第一项改名。
	var first models.ChecklistTemplateItem
	if err := db.Where("form = ?", models.FormWeb).Order("sort asc").First(&first).Error; err != nil {
		t.Fatal(err)
	}
	first.ItemName = "改名后的模板项"
	if err := db.Save(&first).Error; err != nil {
		t.Fatal(err)
	}

	// 项目 A 的清单不受影响。
	var after []models.ChecklistItem
	if err := db.Where("project_id = ?", 1).Order("sort asc").Find(&after).Error; err != nil {
		t.Fatal(err)
	}
	assertNames(t, names(after), names(before))

	// 新项目 B 用新模板：第一项是改名后的项。
	if _, err := GenerateForProject(db, 2, []string{models.FormWeb}); err != nil {
		t.Fatalf("generate for B: %v", err)
	}
	var bItems []models.ChecklistItem
	if err := db.Where("project_id = ?", 2).Order("sort asc").Find(&bItems).Error; err != nil {
		t.Fatal(err)
	}
	want := formTemplateNames(models.FormWeb)
	want[0] = "改名后的模板项"
	assertNames(t, names(bItems), want)
}
