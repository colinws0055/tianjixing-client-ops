package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"gorm.io/gorm"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/project/models"
	dto "tianjixing/client-ops/app/project/service/dto"
	uploadmodels "tianjixing/client-ops/app/upload/models"
	"tianjixing/client-ops/common/actions"
	ext "tianjixing/client-ops/config"
)

// openDB 打开独立的内存库，迁移项目表、清单两张表与 material_file
// （GenerateForProject 自 R2-4 起连带清理清单项的素材行），并插入默认模板项。
// Expand 自 R2-1 起读 checklist_template_item，不灌模板则清单生成为空。
func openDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.Project{}, &checklistmodels.ChecklistTemplateItem{}, &checklistmodels.ChecklistItem{}, &uploadmodels.MaterialFile{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	// 先 copy 再 Create：GORM 会把自增主键回写到切片元素，不能直接用包级全局种子。
	seeds := append([]checklistmodels.ChecklistTemplateItem{}, checklistmodels.DefaultTemplateSeeds...)
	if err := db.Create(&seeds).Error; err != nil {
		t.Fatalf("seed templates: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	// 内存库在连接关闭后即消失，单连接保证整个用例看到同一份数据。
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	return db
}

// formTemplateNames 返回某形态在默认模板中的全部项名（按模板顺序）。
func formTemplateNames(form string) []string {
	var out []string
	for _, t := range checklistmodels.DefaultTemplateSeeds {
		if t.Form == form {
			out = append(out, t.ItemName)
		}
	}
	return out
}

// formItemCount 返回某形态在默认模板中的项数，清单行数据此断言。
func formItemCount(form string) int {
	return len(formTemplateNames(form))
}

func itemNames(rows []checklistmodels.ChecklistItem) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ItemName)
	}
	return out
}

func assertItemNames(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("清单项名 = %v, want %v", got, want)
	}
}

func insertProject(t *testing.T, db *gorm.DB, status string) int {
	t.Helper()
	p := models.Project{ProjectName: "示例项目", Forms: "web", Status: status}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("insert project: %v", err)
	}
	return p.ProjectId
}

func statusOf(t *testing.T, db *gorm.DB, id int) string {
	t.Helper()
	var p models.Project
	if err := db.First(&p, id).Error; err != nil {
		t.Fatalf("load project: %v", err)
	}
	return p.Status
}

func TestTransitionSuccessAndRejected(t *testing.T) {
	db := openDB(t, "TestTransitionSuccessAndRejected")
	id := insertProject(t, db, models.StatusInProgress)

	if err := Transition(db, id, models.StatusMaintenance, 1, allowAll); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("进行中→维护期 应被拒，得到 %v", err)
	}
	if got := statusOf(t, db, id); got != models.StatusInProgress {
		t.Fatalf("被拒后状态变了：%s", got)
	}

	if err := Transition(db, id, models.StatusPendingDelivery, 1, allowAll); err != nil {
		t.Fatalf("进行中→待交付 应成功：%v", err)
	}
	if got := statusOf(t, db, id); got != models.StatusPendingDelivery {
		t.Fatalf("状态 = %s, want 待交付", got)
	}
}

func TestTransitionNotFound(t *testing.T) {
	db := openDB(t, "TestTransitionNotFound")
	if err := Transition(db, 99999, models.StatusPendingDelivery, 1, allowAll); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("不存在的项目应返回 ErrProjectNotFound，得到 %v", err)
	}
}

// allowAll 是不做数据范围过滤的 scope，等价于「全部」数据权限。
func allowAll(d *gorm.DB) *gorm.DB { return d }

// selfScope 与生产路径一致：开启数据权限，按「本人」范围（create_by = 用户）过滤。
func selfScope(t *testing.T, userId int) func(*gorm.DB) *gorm.DB {
	t.Helper()
	prev := config.ApplicationConfig.EnableDP
	config.ApplicationConfig.EnableDP = true
	t.Cleanup(func() { config.ApplicationConfig.EnableDP = prev })
	return actions.Permission("project", &actions.DataPermission{DataScope: actions.DataScopeSelf, UserId: userId})
}

// 「本人」范围改他人项目：应返回项目不存在，且状态不变；改本人项目照常成功。
func TestTransitionOutOfScopeIsNotFound(t *testing.T) {
	db := openDB(t, "TestTransitionOutOfScopeIsNotFound")
	other := models.Project{ProjectName: "他人项目", Forms: "web", Status: models.StatusInProgress}
	other.CreateBy = 2
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	scope := selfScope(t, 1)
	if err := Transition(db, other.ProjectId, models.StatusPendingDelivery, 1, scope); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("本人范围改他人项目应返回 ErrProjectNotFound，得到 %v", err)
	}
	if got := statusOf(t, db, other.ProjectId); got != models.StatusInProgress {
		t.Fatalf("越权流转后状态被改动：%s", got)
	}
	own := models.Project{ProjectName: "本人项目", Forms: "web", Status: models.StatusInProgress}
	own.CreateBy = 1
	if err := db.Create(&own).Error; err != nil {
		t.Fatal(err)
	}
	if err := Transition(db, own.ProjectId, models.StatusPendingDelivery, 1, scope); err != nil {
		t.Fatalf("本人项目应可流转：%v", err)
	}
}

func TestCreateProjectGeneratesChecklist(t *testing.T) {
	db := openDB(t, "TestCreateProjectGeneratesChecklist")
	p := &models.Project{ProjectName: "官网项目", Forms: "web,miniapp"}
	if err := CreateProject(db, p, 7); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if p.Status != models.StatusInProgress {
		t.Errorf("新建状态 = %s, want 进行中", p.Status)
	}
	var items []checklistmodels.ChecklistItem
	if err := db.Where("project_id = ?", p.ProjectId).Order("sort asc").Find(&items).Error; err != nil {
		t.Fatal(err)
	}
	want := append(formTemplateNames("web"), formTemplateNames("miniapp")...)
	assertItemNames(t, itemNames(items), want)
}

func TestCreateProjectRollsBackWhenChecklistFails(t *testing.T) {
	db := openDB(t, "TestCreateProjectRollsBackWhenChecklistFails")
	// 删掉清单表使钩子失败，验证项目不落库。
	if err := db.Migrator().DropTable(&checklistmodels.ChecklistItem{}); err != nil {
		t.Fatal(err)
	}
	p := &models.Project{ProjectName: "应回滚", Forms: "web"}
	if err := CreateProject(db, p, 1); err == nil {
		t.Fatal("清单表缺失时应返回错误")
	}
	var n int64
	db.Model(&models.Project{}).Where("project_name = ?", "应回滚").Count(&n)
	if n != 0 {
		t.Fatalf("清单失败后项目仍落库，行数 = %d", n)
	}
}

func TestUpdateProjectRegeneratesOnlyWhenFormsChange(t *testing.T) {
	db := openDB(t, "TestUpdateProjectRegeneratesOnlyWhenFormsChange")
	p := &models.Project{ProjectName: "改形态", Forms: "web"}
	if err := CreateProject(db, p, 1); err != nil {
		t.Fatal(err)
	}
	allow := func(d *gorm.DB) *gorm.DB { return d }

	// 形态不变：清单保持原样。
	if err := UpdateProject(db, &models.Project{ProjectId: p.ProjectId, ProjectName: "改名", Forms: "web"}, 1, allow); err != nil {
		t.Fatal(err)
	}
	var n int64
	db.Model(&checklistmodels.ChecklistItem{}).Where("project_id = ?", p.ProjectId).Count(&n)
	webCount := int64(formItemCount("web"))
	if n != webCount {
		t.Fatalf("形态未变清单行数 = %d, want %d", n, webCount)
	}

	// 形态变为 web,cloud：清旧插新，行数等于两形态项数之和。
	if err := UpdateProject(db, &models.Project{ProjectId: p.ProjectId, ProjectName: "改名", Forms: "web,cloud"}, 1, allow); err != nil {
		t.Fatal(err)
	}
	db.Model(&checklistmodels.ChecklistItem{}).Where("project_id = ?", p.ProjectId).Count(&n)
	if want := int64(formItemCount("web") + formItemCount("cloud")); n != want {
		t.Fatalf("形态变更后清单行数 = %d, want %d", n, want)
	}
}

// 最终审查修复 1：形态变更触发清旧时，被删素材行对应的盘上文件在事务
// 提交成功后一并删除；root 未配置（空串）时跳过清理且不影响编辑结果。
func TestUpdateProjectPurgesDiskFilesOnFormsChange(t *testing.T) {
	db := openDB(t, "TestUpdateProjectPurgesDiskFilesOnFormsChange")
	p := &models.Project{ProjectName: "形态变更清文件", Forms: "web"}
	if err := CreateProject(db, p, 1); err != nil {
		t.Fatal(err)
	}
	allow := func(d *gorm.DB) *gorm.DB { return d }

	// 给现有清单项挂一个素材行与对应盘上文件。
	var items []checklistmodels.ChecklistItem
	if err := db.Where("project_id = ?", p.ProjectId).Find(&items).Error; err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("项目应已生成清单项")
	}
	stored := "33333333-3333-3333-3333-333333333333.pdf"
	mf := uploadmodels.MaterialFile{ChecklistItemId: items[0].Id, OriginalName: "旧资料.pdf",
		StoredName: stored, Size: 1, Channel: uploadmodels.ChannelInternal, UploaderId: 1}
	mf.CreateBy = 1
	if err := db.Create(&mf).Error; err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, stored), []byte("fake"), 0o640); err != nil {
		t.Fatal(err)
	}
	prev := ext.ExtConfig.Upload.Path
	ext.ExtConfig.Upload.Path = root
	t.Cleanup(func() { ext.ExtConfig.Upload.Path = prev })

	if err := UpdateProject(db, &models.Project{ProjectId: p.ProjectId, ProjectName: "形态变更", Forms: "cloud"}, 1, allow); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, stored)); !os.IsNotExist(err) {
		t.Errorf("形态变更后旧素材文件应被清理（stat err = %v）", err)
	}
	var rows int64
	db.Unscoped().Model(&uploadmodels.MaterialFile{}).Where("checklist_item_id = ?", items[0].Id).Count(&rows)
	if rows != 0 {
		t.Errorf("旧素材行应已清，剩 %d 行", rows)
	}
}

func TestParseForms(t *testing.T) {
	ok := []struct{ in, want string }{
		{"web", "web"},
		{"miniapp,web", "web,miniapp"},
		{" cloud , web ,web", "web,cloud"},
		{"web,miniapp,cloud", "web,miniapp,cloud"},
	}
	for _, c := range ok {
		got, err := dto.ParseForms(c.in)
		if err != nil {
			t.Errorf("ParseForms(%q) 错误：%v", c.in, err)
			continue
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("ParseForms(%q) = %v, want %s", c.in, got, c.want)
		}
	}
	for _, in := range []string{"", " ", ",", "web,desktop"} {
		if _, err := dto.ParseForms(in); err == nil {
			t.Errorf("ParseForms(%q) 应被拒绝", in)
		}
	}
}
