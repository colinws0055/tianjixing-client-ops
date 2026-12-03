package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "tianjixing/client-ops/app/admin/models"
	common "tianjixing/client-ops/common/models"
)

// openR3FixDB 建出 R3-M 之后的库形状：先跑 1786700060000（alert-rule
// DELETE 授权已存在），本迁移在其上生效。
func openR3FixDB(t *testing.T) *gorm.DB {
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
	runR3Migrate(t, db)
	return db
}

func runR3FixMigrate(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := _1786700061000AlertRuleNoDelete(db, "1786700061000"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// I4 钉子：跑完后 alert-rule DELETE 在三张表均无痕迹（sys_api、
// casbin_rule、sys_menu_api_rule），GET/POST/PUT 不受影响。
func TestR3FixRevokesAlertRuleDelete(t *testing.T) {
	db := openR3FixDB(t)
	runR3FixMigrate(t, db)

	var n int64
	// sys_api 走软删：运行时查询（默认排除软删行）必须看不到。
	db.Model(&adminmodels.SysApi{}).Where("path = ? AND action = ?", "/api/v1/alert-rule", "DELETE").Count(&n)
	if n != 0 {
		t.Errorf("sys_api 运行时仍可见 alert-rule DELETE %d 行", n)
	}
	db.Table("casbin_rule").Where("ptype = 'p' AND v1 = ? AND v2 = ?", "/api/v1/alert-rule", "DELETE").Count(&n)
	if n != 0 {
		t.Errorf("casbin_rule 仍残留 alert-rule DELETE %d 条", n)
	}
	// sys_menu_api_rule 通过绑定表联查：残留即失败。
	db.Table("sys_menu_api_rule").
		Joins("JOIN sys_api ON sys_api.id = sys_menu_api_rule.sys_api_id").
		Where("sys_api.path = ? AND sys_api.action = ?", "/api/v1/alert-rule", "DELETE").
		Count(&n)
	if n != 0 {
		t.Errorf("sys_menu_api_rule 仍残留 alert-rule DELETE 绑定 %d 行", n)
	}
	// 其余 alert-rule 接口不受牵连。
	db.Model(&adminmodels.SysApi{}).Where("path = ? AND action IN ?", "/api/v1/alert-rule", []string{"GET", "POST", "PUT"}).Count(&n)
	if n != 3 {
		t.Errorf("alert-rule GET/POST/PUT = %d 行, want 3", n)
	}
}

// I5 钉子：工单备注接口登记 sys_api、绑「工单」菜单、授 admin casbin。
func TestR3FixSeedsTicketCommentApi(t *testing.T) {
	db := openR3FixDB(t)
	runR3FixMigrate(t, db)

	var n int64
	db.Model(&adminmodels.SysApi{}).Where("path = ? AND action = ?", "/api/v1/ticket/:id/comment", "POST").Count(&n)
	if n != 1 {
		t.Fatalf("sys_api 工单备注 = %d 行, want 1", n)
	}
	db.Table("casbin_rule").Where("ptype = 'p' AND v0 = 'admin' AND v1 = ? AND v2 = ?", "/api/v1/ticket/:id/comment", "POST").Count(&n)
	if n != 1 {
		t.Errorf("admin casbin 工单备注 = %d 条, want 1", n)
	}
	var menu adminmodels.SysMenu
	if err := db.Where("component = ?", "/ticket/index").First(&menu).Error; err != nil {
		t.Fatal(err)
	}
	if got := db.Model(&menu).Association("SysApi").Count(); got != 7 {
		t.Errorf("「工单」菜单绑定接口 %d 个, want 7（六接口 + 备注）", got)
	}
}

// 重跑 no-op：删掉版本行模拟中途失败后重试，各表计数不变。
func TestR3FixReRunIsNoOp(t *testing.T) {
	db := openR3FixDB(t)
	runR3FixMigrate(t, db)

	counts := func() (apis, policies, binds int64) {
		db.Model(&adminmodels.SysApi{}).Count(&apis)
		db.Table("casbin_rule").Where("ptype = 'p'").Count(&policies)
		db.Table("sys_menu_api_rule").Count(&binds)
		return
	}
	beforeAPIs, beforePolicies, beforeBinds := counts()

	if err := db.Where("version = ?", "1786700061000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatal(err)
	}
	runR3FixMigrate(t, db)

	afterAPIs, afterPolicies, afterBinds := counts()
	if afterAPIs != beforeAPIs || afterPolicies != beforePolicies || afterBinds != beforeBinds {
		t.Errorf("重跑后计数变化：apis %d→%d policies %d→%d binds %d→%d",
			beforeAPIs, afterAPIs, beforePolicies, afterPolicies, beforeBinds, afterBinds)
	}
	var n int64
	db.Model(&common.Migration{}).Where("version = ?", "1786700061000").Count(&n)
	if n != 1 {
		t.Errorf("重跑后版本行 = %d, want 1", n)
	}
}

// 全新库无 alert-rule DELETE 行（如未来种子压缩后首跑）：跳过删除不报错。
func TestR3FixSkipsWhenDeleteAbsent(t *testing.T) {
	db := openR3FixDB(t)
	// 手工抹掉 DELETE 三处痕迹，模拟「从未登记」的库形状。
	if err := _1786700061000AlertRuleNoDelete(db, "warmup"); err != nil {
		t.Fatal(err)
	}
	db.Where("version IN ?", []string{"1786700061000", "warmup"}).Delete(&common.Migration{})

	var n int64
	db.Model(&adminmodels.SysApi{}).Where("path = ? AND action = ?", "/api/v1/alert-rule", "DELETE").Count(&n)
	if n != 0 {
		t.Fatalf("夹具前提失败：DELETE 仍存在 %d 行", n)
	}
	runR3FixMigrate(t, db)

	db.Model(&adminmodels.SysApi{}).Where("path = ? AND action = ?", "/api/v1/ticket/:id/comment", "POST").Count(&n)
	if n != 1 {
		t.Errorf("DELETE 缺失时备注接口仍应登记: %d", n)
	}
}
