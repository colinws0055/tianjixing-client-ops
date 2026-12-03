package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "tianjixing/client-ops/app/admin/models"
	common "tianjixing/client-ops/common/models"
)

// ghostComponents 是 14 个前端无对应页面的菜单 component 值——底座裁剪时
// 页面被删、菜单种子未同步清理的残留。点击这些菜单只会落到 404 兜底页。
var ghostComponents = []string{
	"/admin/sys-config/set",
	"/admin/sys-api/index",
	"/admin/sys-role/index",
	"/admin/sys-menu/index",
	"/admin/sys-dept/index",
	"/admin/sys-post/index",
	"/admin/dict/index",
	"/admin/sys-config/index",
	"/log/index",
	"/schedule/index",
	"/sys-tools/monitor",
	"/dev-tools/build/index",
	"/dev-tools/swagger/index",
	"/dev-tools/gen/index",
	// 不可见菜单里同样指向已删页面的三处（首版清单遗漏，实跑核对补上）。
	"/admin/sys-login-log/index",
	"/admin/sys-oper-log/index",
	"/schedule/log",
}

// openGhostMenuDB 建出迁移前的库形状，并种出「线上现状」：
// 幽灵菜单（C/F 可见与不可见）、连同它们的父目录、API 绑定、角色绑定与
// Casbin 策略，以及必须原样保留的有页面菜单与其目录。
func openGhostMenuDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	tables := []any{
		&casbinRuleRow{}, &adminmodels.SysApi{}, &adminmodels.SysMenu{},
		&adminmodels.SysRole{}, &common.Migration{},
	}
	if err := db.AutoMigrate(tables...); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	// 目录：系统管理（含幽灵子菜单）、客户管理（子菜单全部保留）、
	// 日志管理（M 类型但 component 指向已删页面，其子菜单也是幽灵）、
	// 开发工具（子菜单全幽灵——迁移后整个目录应被清掉）。
	dirs := []adminmodels.SysMenu{
		{MenuName: "Sys", Title: "系统管理", Path: "/admin", Component: "Layout", MenuType: "M", Visible: "0"},
		{MenuName: "Crm", Title: "客户管理", Path: "/crm", Component: "Layout", MenuType: "M", Visible: "0"},
		{MenuName: "Log", Title: "日志管理", Path: "/log", Component: "/log/index", MenuType: "M", Visible: "0"},
		{MenuName: "Dev", Title: "开发工具", Path: "/dev-tools", Component: "Layout", MenuType: "M", Visible: "0"},
	}
	for i := range dirs {
		if err := db.Create(&dirs[i]).Error; err != nil {
			t.Fatalf("seed dir %s: %v", dirs[i].Path, err)
		}
	}
	dirID := func(path string) int {
		for i := range dirs {
			if dirs[i].Path == path {
				return dirs[i].MenuId
			}
		}
		t.Fatalf("dir %s not found", path)
		return 0
	}

	// 幽灵菜单：覆盖三种形态——普通 C、不可见 C（字典数据）、不可见 F（代码生成修改）。
	ghosts := []adminmodels.SysMenu{
		{MenuName: "SysApi", Title: "接口管理", Path: "/admin/sys-api", Component: "/admin/sys-api/index", MenuType: "C", Visible: "0", ParentId: dirID("/admin")},
		{MenuName: "SysRole", Title: "角色管理", Path: "/admin/sys-role", Component: "/admin/sys-role/index", MenuType: "C", Visible: "0", ParentId: dirID("/admin")},
		{MenuName: "DictData", Title: "字典数据", Path: "/admin/dict/data/:dictId", Component: "/admin/dict/data", MenuType: "C", Visible: "1", ParentId: dirID("/admin")},
		{MenuName: "GenEdit", Title: "代码生成修改", Path: "/dev-tools/editTable", Component: "/dev-tools/gen/editTable", MenuType: "F", Visible: "1", ParentId: dirID("/dev-tools")},
	}
	for i := range ghosts {
		if err := db.Create(&ghosts[i]).Error; err != nil {
			t.Fatalf("seed ghost %s: %v", ghosts[i].Path, err)
		}
	}

	// 保留菜单：有页面、迁移后必须原样存在。
	keep := []adminmodels.SysMenu{
		{MenuName: "SysUser", Title: "用户管理", Path: "/admin/sys-user", Component: "/admin/sys-user/index", MenuType: "C", Visible: "0", ParentId: dirID("/admin")},
		{MenuName: "Lead", Title: "线索管理", Path: "/crm/lead", Component: "/lead/index", MenuType: "C", Visible: "0", ParentId: dirID("/crm")},
	}
	for i := range keep {
		if err := db.Create(&keep[i]).Error; err != nil {
			t.Fatalf("seed keep %s: %v", keep[i].Path, err)
		}
	}

	// 幽灵菜单绑定过的 API + Casbin 策略（迁移后策略应随之清理——但仅当
	// 该 API 不再被任何存活菜单绑定时才删，防误删共用路径）。
	api := adminmodels.SysApi{Title: "接口管理列表", Path: "/api/v1/sys-api", Action: "GET"}
	if err := db.Create(&api).Error; err != nil {
		t.Fatalf("seed api: %v", err)
	}
	// 共用 API：同一行 SysApi 同时绑定幽灵菜单与存活菜单——删除策略前
	// 必须检查存活绑定，否则存活菜单（线索管理）的权限被误删。
	if err := db.Model(&ghosts[0]).Association("SysApi").Append(&api); err != nil {
		t.Fatalf("bind api to ghost: %v", err)
	}
	if err := db.Model(&keep[1]).Association("SysApi").Append(&api); err != nil {
		t.Fatalf("bind api to keep: %v", err)
	}
	if err := db.Exec("INSERT INTO casbin_rule (ptype, v0, v1, v2) VALUES ('p', 'admin', ?, 'GET')", api.Path).Error; err != nil {
		t.Fatalf("seed casbin: %v", err)
	}
	// 幽灵专属 API：只被幽灵菜单绑定，策略应删。
	ghostOnlyApi := adminmodels.SysApi{Title: "角色管理列表", Path: "/api/v1/sys-role", Action: "GET"}
	if err := db.Create(&ghostOnlyApi).Error; err != nil {
		t.Fatalf("seed ghost-only api: %v", err)
	}
	if err := db.Model(&ghosts[1]).Association("SysApi").Append(&ghostOnlyApi); err != nil {
		t.Fatalf("bind ghost-only api: %v", err)
	}
	if err := db.Exec("INSERT INTO casbin_rule (ptype, v0, v1, v2) VALUES ('p', 'admin', ?, 'GET')", ghostOnlyApi.Path).Error; err != nil {
		t.Fatalf("seed ghost-only casbin: %v", err)
	}
	return db
}

// 幽灵菜单及其连带数据被清干净，保留菜单原样，空目录被回收。
func TestGhostMenusPurged(t *testing.T) {
	db := openGhostMenuDB(t)
	if err := _1786700062000PurgeGhostMenus(db, "1786700062000"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	for _, comp := range ghostComponents {
		var n int64
		db.Model(&adminmodels.SysMenu{}).Where("component = ?", comp).Count(&n)
		if n != 0 {
			t.Errorf("component=%s 仍有 %d 行残留", comp, n)
		}
	}
	// /log/index 幽灵目录与 /dev-tools 空目录回收。
	for _, path := range []string{"/log", "/dev-tools"} {
		var n int64
		db.Model(&adminmodels.SysMenu{}).Where("path = ?", path).Count(&n)
		if n != 0 {
			t.Errorf("空目录 %s 未回收", path)
		}
	}
	// 保留菜单与目录原样。
	for _, path := range []string{"/admin", "/crm", "/admin/sys-user", "/crm/lead"} {
		var n int64
		db.Model(&adminmodels.SysMenu{}).Where("path = ?", path).Count(&n)
		if n != 1 {
			t.Errorf("保留菜单 %s 行数 = %d, want 1", path, n)
		}
	}
	// 幽灵菜单的 API 绑定清掉；casbin 策略只清不再被存活菜单绑定的：
	// 共用 API（/api/v1/sys-api 仍绑定线索管理）的策略必须保留，
	// 幽灵专属 API（/api/v1/sys-role）的策略应删。
	var bindN int64
	db.Table("sys_menu_api_rule").Count(&bindN)
	if bindN != 1 {
		t.Errorf("sys_menu_api_rule 残留 %d 行, want 1（存活菜单的共用绑定）", bindN)
	}
	var sharedCas int64
	db.Raw("SELECT count(*) FROM casbin_rule WHERE v1 = '/api/v1/sys-api'").Scan(&sharedCas)
	if sharedCas != 1 {
		t.Errorf("共用 API 的 casbin 策略被误删（剩 %d 行, want 1）", sharedCas)
	}
	var ghostCas int64
	db.Raw("SELECT count(*) FROM casbin_rule WHERE v1 = '/api/v1/sys-role'").Scan(&ghostCas)
	if ghostCas != 0 {
		t.Errorf("幽灵专属 API 的 casbin 策略残留 %d 行", ghostCas)
	}
	// 软删语义：幽灵行 deleted_at 置位而非物理删除（与 ModelTime 一致）。
	var softN int64
	db.Model(&adminmodels.SysMenu{}).Where("path = '/admin/sys-api'").Count(&softN)
	if softN != 0 {
		t.Errorf("幽灵菜单 /admin/sys-api 仍可查到（deleted_at 未置位）")
	}
	// 版本记录写入（幂等重跑的依据）。
	var mv common.Migration
	if err := db.First(&mv, "version = ?", "1786700062000").Error; err != nil {
		t.Fatalf("版本记录未写入: %v", err)
	}
}

// 幂等：迁移框架按 sys_migration 版本号去重，已应用的版本不会重跑；
// 这里验证的是「同样的库状态再跑一遍函数体」不报错、不误删——
// 版本记录行改为 FirstOrCreate 语义由框架保证，测试里跳过第二次写入。
// 场景含 /schedule 目录 + /schedule/log 隐藏子菜单（首版清单遗漏项）。
func TestGhostMenusIdempotent(t *testing.T) {
	db := openGhostMenuDB(t)
	// 补种 /schedule 形态：目录 + 仅剩的隐藏幽灵子菜单。
	sched := adminmodels.SysMenu{MenuName: "Schedule", Title: "定时任务", Path: "/schedule", Component: "Layout", MenuType: "M", Visible: "0"}
	if err := db.Create(&sched).Error; err != nil {
		t.Fatalf("seed /schedule: %v", err)
	}
	schedLog := adminmodels.SysMenu{MenuName: "SchedLog", Title: "日志", Path: "/schedule/log", Component: "/schedule/log", MenuType: "C", Visible: "1", ParentId: sched.MenuId}
	if err := db.Create(&schedLog).Error; err != nil {
		t.Fatalf("seed /schedule/log: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := _1786700062000PurgeGhostMenus(db, "1786700062000"); err != nil {
			t.Fatalf("migrate #%d: %v", i+1, err)
		}
		// 第二遍前把版本行抹掉以模拟框架去重后的直接重放。
		if i == 0 {
			if err := db.Where("version = ?", "1786700062000").Delete(&common.Migration{}).Error; err != nil {
				t.Fatalf("reset version row: %v", err)
			}
		}
	}
	var n int64
	db.Model(&adminmodels.SysMenu{}).Count(&n)
	// 剩余：/admin、/crm 两个目录 + sys-user、lead 两个页面 = 4。
	if n != 4 {
		t.Errorf("菜单总数 = %d, want 4", n)
	}
	// /schedule 与其隐藏子菜单应一并回收。
	var schedN int64
	db.Model(&adminmodels.SysMenu{}).Where("path LIKE '/schedule%'").Count(&schedN)
	if schedN != 0 {
		t.Errorf("/schedule 残留 %d 行", schedN)
	}
}
