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

// openR3MenuDB 建出迁移前的库形状：五张相关表 + admin 角色。R3 的两个目录
// 均为本迁移新建，不依赖 R1/R2 菜单事实。
func openR3MenuDB(t *testing.T) *gorm.DB {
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
	return db
}

// runR3Migrate 跑一遍迁移体（版本行按迁移框架传入的形状写入）。
func runR3Migrate(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := _1786700060000R3Menus(db, "1786700060000"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// r3WantApis 是 R3 应登记的全部 19 条接口（path, action），断言即清单。
var r3WantApis = [][2]string{
	{"/api/v1/alert-rule", "GET"},
	{"/api/v1/alert-rule", "POST"},
	{"/api/v1/alert-rule", "PUT"},
	{"/api/v1/alert-rule", "DELETE"},
	{"/api/v1/alert-record", "GET"},
	{"/api/v1/alert-record/claim", "PUT"},
	{"/api/v1/ticket", "GET"},
	{"/api/v1/ticket/:id", "GET"},
	{"/api/v1/ticket", "POST"},
	{"/api/v1/ticket", "PUT"},
	{"/api/v1/ticket/status", "PUT"},
	{"/api/v1/ticket/assign", "PUT"},
	{"/api/v1/audit-log", "GET"},
	{"/api/v1/ledger-import/customer", "POST"},
	{"/api/v1/ledger-import/customer/template", "GET"},
	{"/api/v1/ledger-import/contract", "POST"},
	{"/api/v1/ledger-import/contract/template", "GET"},
	{"/api/v1/ledger-import/resource", "POST"},
	{"/api/v1/ledger-import/resource/template", "GET"},
}

// 首跑写入：两个目录 + 四个页面菜单落在正确父级下，字段齐全。
func TestR3MenusSeedsDirectoriesAndPages(t *testing.T) {
	db := openR3MenuDB(t)
	runR3Migrate(t, db)

	loadDir := func(path, wantName, wantTitle string, wantSort int) adminmodels.SysMenu {
		t.Helper()
		var m adminmodels.SysMenu
		if err := db.Where("path = ? AND menu_type = ?", path, "M").First(&m).Error; err != nil {
			t.Fatalf("目录 %s 未建出: %v", path, err)
		}
		if m.ParentId != 0 {
			t.Errorf("%s parent_id = %d, want 0", path, m.ParentId)
		}
		if m.MenuName != wantName || m.Title != wantTitle {
			t.Errorf("%s menu_name/title = %q/%q, want %q/%q", path, m.MenuName, m.Title, wantName, wantTitle)
		}
		if m.Component != "Layout" || m.Permission != "" {
			t.Errorf("%s component/permission = %q/%q, want Layout/空", path, m.Component, m.Permission)
		}
		if m.Sort != wantSort {
			t.Errorf("%s sort = %d, want %d", path, m.Sort, wantSort)
		}
		return m
	}
	alertDir := loadDir("/alert", "Alert", "提醒管理", 35)
	serviceDir := loadDir("/aftersales", "AfterSales", "售后管理", 38)

	pages := []struct {
		component, name, title, path, permission string
		parent                                    adminmodels.SysMenu
	}{
		{"/alert/rule", "AlertRule", "提醒规则", "/alert/rule", "alert:rule:list", alertDir},
		{"/alert/record", "AlertRecord", "提醒记录", "/alert/record", "alert:record:list", alertDir},
		{"/ticket/index", "Ticket", "工单", "/ticket/index", "ticket:ticket:list", serviceDir},
		{"/ledger/import", "LedgerImport", "台账导入", "/ledger/import", "ledger:import:customer", serviceDir},
	}
	for _, p := range pages {
		var m adminmodels.SysMenu
		if err := db.Where("component = ? AND menu_type = ?", p.component, "C").First(&m).Error; err != nil {
			t.Fatalf("页面 %s 未建出: %v", p.component, err)
		}
		if m.ParentId != p.parent.MenuId {
			t.Errorf("%s parent_id = %d, want 目录 %d", p.component, m.ParentId, p.parent.MenuId)
		}
		if m.MenuName != p.name || m.Title != p.title || m.Path != p.path {
			t.Errorf("%s menu_name/title/path = %q/%q/%q, want %q/%q/%q",
				p.component, m.MenuName, m.Title, m.Path, p.name, p.title, p.path)
		}
		if m.Permission != p.permission {
			t.Errorf("%s permission = %q, want %q", p.component, m.Permission, p.permission)
		}
		if m.Sort > 127 {
			t.Errorf("%s sort = %d 超 127", p.component, m.Sort)
		}
		wantPrefix := p.parent.Paths + "/"
		if len(m.Paths) <= len(wantPrefix) || m.Paths[:len(wantPrefix)] != wantPrefix {
			t.Errorf("%s paths = %q, 应以父级 paths %q 开头", p.component, m.Paths, p.parent.Paths)
		}
	}
}

// 首跑写入：sys_api 登记 19 条；casbin_rule 给 admin 全量授权；sys_role_menu
// 六行（两目录 + 四页面）；audit-log 无所属菜单，不进 sys_menu_api_rule。
func TestR3MenusRegistersApisAndGrants(t *testing.T) {
	db := openR3MenuDB(t)
	runR3Migrate(t, db)

	var n int64
	db.Model(&adminmodels.SysApi{}).Count(&n)
	if n != int64(len(r3WantApis)) {
		t.Errorf("sys_api 共 %d 行, want %d", n, len(r3WantApis))
	}
	for _, a := range r3WantApis {
		db.Model(&adminmodels.SysApi{}).Where("path = ? AND action = ?", a[0], a[1]).Count(&n)
		if n != 1 {
			t.Errorf("sys_api (%s %s) = %d 行, want 1", a[1], a[0], n)
		}
	}

	db.Table("casbin_rule").Where("ptype = 'p' AND v0 = 'admin'").Count(&n)
	if n != int64(len(r3WantApis)) {
		t.Errorf("admin casbin 策略 %d 条, want %d", n, len(r3WantApis))
	}
	// 抽查授权行 path/action 与登记一致。
	for _, a := range [][2]string{{"/api/v1/audit-log", "GET"}, {"/api/v1/ticket/assign", "PUT"}} {
		db.Table("casbin_rule").Where("ptype = 'p' AND v0 = 'admin' AND v1 = ? AND v2 = ?", a[0], a[1]).Count(&n)
		if n != 1 {
			t.Errorf("casbin (%s %s) = %d 条, want 1", a[1], a[0], n)
		}
	}

	var role adminmodels.SysRole
	if err := db.Where("role_key = ?", "admin").First(&role).Error; err != nil {
		t.Fatal(err)
	}
	db.Table("sys_role_menu").Where("role_id = ?", role.RoleId).Count(&n)
	if n != 6 {
		t.Errorf("sys_role_menu %d 行, want 6（两目录+四页面）", n)
	}

	// 菜单-接口绑定：提醒规则 4、提醒记录 2、工单 6、台账导入 6；
	// audit-log 无所属菜单，sys_menu_api_rule 总数 = 18（19 - 1）。
	wantBind := map[string]int64{
		"/alert/rule":   4,
		"/alert/record": 2,
		"/ticket/index": 6,
		"/ledger/import": 6,
	}
	for component, want := range wantBind {
		var m adminmodels.SysMenu
		if err := db.Where("component = ?", component).First(&m).Error; err != nil {
			t.Fatalf("load %s: %v", component, err)
		}
		if got := db.Model(&m).Association("SysApi").Count(); got != want {
			t.Errorf("%s 绑定接口 %d 个, want %d", component, got, want)
		}
	}
	db.Table("sys_menu_api_rule").Count(&n)
	if n != 18 {
		t.Errorf("sys_menu_api_rule %d 行, want 18（audit-log 不绑菜单）", n)
	}
}

// 重跑 no-op：删掉版本行模拟中途失败后重试，菜单/接口/绑定/授权均不重复。
func TestR3MenusReRunIsNoOp(t *testing.T) {
	db := openR3MenuDB(t)
	runR3Migrate(t, db)

	var menus, apis, policies, roleMenus, binds int64
	db.Model(&adminmodels.SysMenu{}).Count(&menus)
	db.Model(&adminmodels.SysApi{}).Count(&apis)
	db.Table("casbin_rule").Where("ptype = 'p'").Count(&policies)
	db.Table("sys_role_menu").Count(&roleMenus)
	db.Table("sys_menu_api_rule").Count(&binds)

	if err := db.Where("version = ?", "1786700060000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	runR3Migrate(t, db)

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
		{"sys_menu_api_rule", binds, func() int64 { db.Table("sys_menu_api_rule").Count(&got); return got }},
	} {
		if q.fn() != q.want {
			t.Errorf("重跑后 %s = %d, 首跑后 = %d（应 no-op）", q.name, got, q.want)
		}
	}

	db.Model(&common.Migration{}).Where("version = ?", "1786700060000").Count(&got)
	if got != 1 {
		t.Errorf("重跑后版本行 = %d, want 1", got)
	}
}

// admin 角色缺失：报错中止，且此前不写任何数据。
func TestR3MenusAbortsWhenAdminRoleMissing(t *testing.T) {
	db := openR3MenuDB(t)
	if err := db.Where("role_key = ?", "admin").Delete(&adminmodels.SysRole{}).Error; err != nil {
		t.Fatal(err)
	}

	err := _1786700060000R3Menus(db, "1786700060000")
	if err == nil {
		t.Fatal("admin 角色缺失时迁移应报错")
	}
	if want := "admin 角色不存在"; !strings.Contains(err.Error(), want) {
		t.Errorf("错误信息 = %q, 应说明 %s", err.Error(), want)
	}

	var n int64
	db.Model(&adminmodels.SysMenu{}).Where("path IN ?", []string{"/alert", "/aftersales"}).Count(&n)
	if n != 0 {
		t.Errorf("admin 缺失时仍写入了 %d 个目录", n)
	}
	db.Table("casbin_rule").Count(&n)
	if n != 0 {
		t.Errorf("admin 缺失时仍写入了 %d 条 casbin 策略", n)
	}
	db.Model(&adminmodels.SysApi{}).Count(&n)
	if n != 0 {
		t.Errorf("admin 缺失时仍写入了 %d 条 sys_api", n)
	}
	db.Model(&common.Migration{}).Count(&n)
	if n != 0 {
		t.Errorf("admin 缺失时仍写入了版本行")
	}
}
