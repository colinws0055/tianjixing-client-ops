package version

import (
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "tianjixing/client-ops/app/admin/models"
	common "tianjixing/client-ops/common/models"
)

// openR2MenuDB 建出迁移前的库形状：五张相关表 + admin 角色 + R1 建好的
// 「客户管理」目录与「项目管理」页（依赖事实），无任何 R2 数据。
func openR2MenuDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	tables := []any{&casbinRuleRow{}, &adminmodels.SysApi{}, &adminmodels.SysMenu{}, &adminmodels.SysRole{}, &common.Migration{}}
	if err := db.AutoMigrate(tables...); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	role := adminmodels.SysRole{RoleKey: "admin", RoleName: "管理员"}
	if err := db.Create(&role).Error; err != nil {
		t.Fatalf("seed admin role: %v", err)
	}
	// R1 的「客户管理」目录（menu_type=M, path=/crm）与「项目管理」页
	//（menu_type=C, component=/project/index），形状与 1786700019000 写出的一致。
	dir := adminmodels.SysMenu{MenuName: "Crm", Title: "客户管理", Path: "/crm", Paths: "/0/1",
		MenuType: "M", Action: "无", ParentId: 0, Component: "Layout", Sort: 10, Visible: "0", IsFrame: "0"}
	if err := db.Create(&dir).Error; err != nil {
		t.Fatalf("seed crm dir: %v", err)
	}
	page := adminmodels.SysMenu{MenuName: "CrmProject", Title: "项目管理", Path: "/crm/project",
		Paths: "/0/1/2", MenuType: "C", Action: "无", Permission: "crm:project:list",
		ParentId: dir.MenuId, Component: "/project/index", Sort: 40, Visible: "0", IsFrame: "0"}
	if err := db.Create(&page).Error; err != nil {
		t.Fatalf("seed crm project page: %v", err)
	}
	return db
}

// runR2Migrate 跑一遍迁移体（版本行按迁移框架传入的形状写入）。
func runR2Migrate(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := _1786700028000R2Menus(db, "1786700028000"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// countR2Menus 数出 sys_menu 中 R2 相关行，并核对关键字段。
func loadR2Menu(t *testing.T, db *gorm.DB, component string) adminmodels.SysMenu {
	t.Helper()
	var m adminmodels.SysMenu
	if err := db.Where("component = ?", component).First(&m).Error; err != nil {
		t.Fatalf("load menu %s: %v", component, err)
	}
	return m
}

// 首跑写入：三个页面菜单 + 云资源管理目录落在正确父级下，字段齐全。
func TestR2MenusSeedsPagesAndDirectory(t *testing.T) {
	db := openR2MenuDB(t)
	runR2Migrate(t, db)

	var crmDir, cloudDir adminmodels.SysMenu
	if err := db.Where("path = ? AND menu_type = ?", "/crm", "M").First(&crmDir).Error; err != nil {
		t.Fatalf("load crm dir: %v", err)
	}
	if err := db.Where("path = ? AND menu_type = ?", "/cloud", "M").First(&cloudDir).Error; err != nil {
		t.Fatalf("云资源管理目录未建出: %v", err)
	}
	if cloudDir.ParentId != 0 {
		t.Errorf("云资源管理 parent_id = %d, want 0", cloudDir.ParentId)
	}
	if cloudDir.MenuName != "Cloud" || cloudDir.Title != "云资源管理" {
		t.Errorf("云资源管理 menu_name/title = %q/%q", cloudDir.MenuName, cloudDir.Title)
	}
	if cloudDir.Component != "Layout" || cloudDir.Permission != "" {
		t.Errorf("目录 component/permission = %q/%q, want Layout/空", cloudDir.Component, cloudDir.Permission)
	}
	if cloudDir.Sort > 127 {
		t.Errorf("云资源管理 sort = %d 超 127", cloudDir.Sort)
	}

	tpl := loadR2Menu(t, db, "/checklist/template")
	if tpl.ParentId != crmDir.MenuId {
		t.Errorf("清单模板 parent_id = %d, want 客户管理目录 %d", tpl.ParentId, crmDir.MenuId)
	}
	if tpl.Path != "/checklist/template" || tpl.MenuName != "ChecklistTemplate" || tpl.Title != "清单模板" {
		t.Errorf("清单模板字段不符: %+v", tpl)
	}
	if tpl.Permission != "checklist:template:list" {
		t.Errorf("清单模板 permission = %q", tpl.Permission)
	}
	if !strings.HasPrefix(tpl.Paths, crmDir.Paths+"/") {
		t.Errorf("清单模板 paths = %q, 应以父级 paths %q 开头", tpl.Paths, crmDir.Paths)
	}

	for _, c := range []struct{ component, name, path string }{
		{"/cloud/account", "CloudAccount", "/cloud/account"},
		{"/cloud/resource", "CloudResource", "/cloud/resource"},
	} {
		m := loadR2Menu(t, db, c.component)
		if m.ParentId != cloudDir.MenuId {
			t.Errorf("%s parent_id = %d, want 云资源管理目录 %d", c.component, m.ParentId, cloudDir.MenuId)
		}
		if m.MenuName != c.name || m.Path != c.path {
			t.Errorf("%s menu_name/path = %q/%q, want %q/%q", c.component, m.MenuName, m.Path, c.name, c.path)
		}
		if m.Sort > 127 {
			t.Errorf("%s sort = %d 超 127", c.component, m.Sort)
		}
	}
}

// 首跑写入：sys_api 登记全部 R2 接口；casbin_rule 与 sys_role_menu 授权到位；
// 「项目管理」页补绑清单项与收集链接接口（绑定数 = R1 的 11 + R2 的 9）。
func TestR2MenusRegistersApisAndGrants(t *testing.T) {
	db := openR2MenuDB(t)
	// R1 已给「项目管理」绑了 11 个接口（含「检查项列表」），先造出这一事实。
	r1Apis := []adminmodels.SysApi{
		{Title: "项目列表", Path: "/api/v1/project", Action: "GET", Type: "BUS"},
		{Title: "检查项列表", Path: "/api/v1/checklist-item", Action: "GET", Type: "BUS"},
	}
	if err := db.Create(&r1Apis).Error; err != nil {
		t.Fatalf("seed r1 apis: %v", err)
	}
	var project adminmodels.SysMenu
	if err := db.Where("component = ?", "/project/index").First(&project).Error; err != nil {
		t.Fatalf("load project menu: %v", err)
	}
	if err := db.Model(&project).Association("SysApi").Append(r1Apis); err != nil {
		t.Fatalf("bind r1 apis: %v", err)
	}
	runR2Migrate(t, db)

	// sys_api：R2 新增的接口都在（抽查边界值），「检查项列表」不重复登记。
	var n int64
	db.Model(&adminmodels.SysApi{}).
		Where("path = ? AND action = ?", "/api/v1/checklist-item", "GET").
		Count(&n)
	if n != 1 {
		t.Errorf("检查项列表登记了 %d 行, want 1（R1 已登记，应复用）", n)
	}
	for _, a := range []struct{ path, action string }{
		{"/api/v1/checklist-template", "POST"},
		{"/api/v1/checklist-item/:id/file", "POST"},
		{"/api/v1/collect-link/revoke", "PUT"},
		{"/api/v1/cloud-account/:id", "GET"},
		{"/api/v1/cloud-resource/price", "PUT"},
	} {
		db.Model(&adminmodels.SysApi{}).Where("path = ? AND action = ?", a.path, a.action).Count(&n)
		if n != 1 {
			t.Errorf("sys_api (%s %s) = %d 行, want 1", a.action, a.path, n)
		}
	}

	// casbin_rule：admin 拿到全部 20 个接口的策略。
	db.Table("casbin_rule").Where("ptype = 'p' AND v0 = 'admin'").Count(&n)
	if n != 20 {
		t.Errorf("admin 策略 %d 条, want 20", n)
	}

	// sys_role_menu：admin 拿到本迁移新授的 5 个菜单（清单模板+云资源管理
	// +云账号+云资源+补绑的项目管理）。「客户管理」目录归 R1 迁移授，
	// 本迁移只定位不新建，也不重复授。
	var role adminmodels.SysRole
	if err := db.Where("role_key = ?", "admin").First(&role).Error; err != nil {
		t.Fatal(err)
	}
	db.Table("sys_role_menu").Where("role_id = ?", role.RoleId).Count(&n)
	if n != 5 {
		t.Errorf("sys_role_menu %d 行, want 5", n)
	}

	// sys_menu_api_rule：项目管理补绑后有 10 个绑定（造出的 2 个 + 补绑 9 个，
	// 其中检查项列表已绑定复用）；清单模板 4 个；云账号 5 个；云资源 2 个。
	want := map[string]int64{
		"/project/index":      10,
		"/checklist/template": 4,
		"/cloud/account":      5,
		"/cloud/resource":     2,
	}
	for component, want := range want {
		var m adminmodels.SysMenu
		if err := db.Where("component = ?", component).First(&m).Error; err != nil {
			t.Fatalf("load %s: %v", component, err)
		}
		if got := db.Model(&m).Association("SysApi").Count(); got != want {
			t.Errorf("%s 绑定接口 %d 个, want %d", component, got, want)
		}
	}
}

// 重跑 no-op：删掉版本行模拟中途失败后重试，菜单/接口/授权均不重复。
func TestR2MenusReRunIsNoOp(t *testing.T) {
	db := openR2MenuDB(t)
	runR2Migrate(t, db)

	var menus, apis, policies, roleMenus int64
	db.Model(&adminmodels.SysMenu{}).Count(&menus)
	db.Model(&adminmodels.SysApi{}).Count(&apis)
	db.Table("casbin_rule").Where("ptype = 'p'").Count(&policies)
	db.Table("sys_role_menu").Count(&roleMenus)

	if err := db.Where("version = ?", "1786700028000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	runR2Migrate(t, db)

	var got int64
	for _, q := range []struct {
		name string
		want int64
		fn   func() int64
	}{
		{"sys_menu", menus, func() int64 { db.Model(&adminmodels.SysMenu{}).Count(&got); return got }},
		{"sys_api", apis, func() int64 { db.Model(&adminmodels.SysApi{}).Count(&got); return got }},
		{"casbin_rule", policies, func() int64 { db.Table("casbin_rule").Where("ptype = 'p'").Count(&got); return got }},
		{"sys_role_menu", roleMenus, func() int64 { db.Table("sys_role_menu").Count(&got); return got }},
	} {
		if q.fn() != q.want {
			t.Errorf("重跑后 %s = %d, 首跑后 = %d（应 no-op）", q.name, got, q.want)
		}
	}

	// 版本行恰好一行。
	db.Model(&common.Migration{}).Where("version = ?", "1786700028000").Count(&got)
	if got != 1 {
		t.Errorf("重跑后版本行 = %d, want 1", got)
	}
}

// admin 角色缺失：报错中止，且此前不写任何数据。
func TestR2MenusAbortsWhenAdminRoleMissing(t *testing.T) {
	db := openR2MenuDB(t)
	if err := db.Where("role_key = ?", "admin").Delete(&adminmodels.SysRole{}).Error; err != nil {
		t.Fatal(err)
	}

	err := _1786700028000R2Menus(db, "1786700028000")
	if err == nil {
		t.Fatal("admin 角色缺失时迁移应报错")
	}
	if !strings.Contains(err.Error(), "admin 角色不存在") {
		t.Errorf("错误信息 = %q, 应说明 admin 角色不存在", err.Error())
	}

	var n int64
	db.Model(&adminmodels.SysMenu{}).Where("component IN ?", []string{"/checklist/template", "/cloud/account", "/cloud/resource"}).Count(&n)
	if n != 0 {
		t.Errorf("admin 缺失时仍写入了 %d 个菜单", n)
	}
	db.Table("casbin_rule").Count(&n)
	if n != 0 {
		t.Errorf("admin 缺失时仍写入了 %d 条 casbin 策略", n)
	}
	db.Model(&common.Migration{}).Count(&n)
	if n != 0 {
		t.Errorf("admin 缺失时仍写入了版本行")
	}
}

// 幂等键含 parent_id：同名组件挂在不同父级下时，不会被误复用——
// 已存在一个挂在别处的 /checklist/template，迁移仍应在目标父级下新建。
func TestR2MenuIdempotencyKeyIncludesParent(t *testing.T) {
	db := openR2MenuDB(t)
	runR2Migrate(t, db)

	// 人为再造一个同名组件挂到其它父级（模拟另一棵树）。
	other := adminmodels.SysMenu{MenuName: "ChecklistTemplateOther", Title: "别处的清单模板",
		Path: "/elsewhere/template", Paths: "/0/99", MenuType: "C", Action: "无",
		ParentId: 0, Component: "/checklist/template", Sort: 10, Visible: "0", IsFrame: "0"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}

	if err := db.Where("version = ?", "1786700028000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatal(err)
	}
	runR2Migrate(t, db)

	var n int64
	db.Model(&adminmodels.SysMenu{}).Where("component = ?", "/checklist/template").Count(&n)
	if n != 2 {
		t.Errorf("同名组件两行（各挂各的父级）应保持 2 行, got %d", n)
	}
	var crmDir adminmodels.SysMenu
	db.Where("path = ? AND menu_type = ?", "/crm", "M").First(&crmDir)
	db.Model(&adminmodels.SysMenu{}).Where("component = ? AND parent_id = ?", "/checklist/template", crmDir.MenuId).Count(&n)
	if n != 1 {
		t.Errorf("客户管理目录下的清单模板应恰 1 行, got %d", n)
	}
}
