package version

import (
	"errors"
	"fmt"
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 挂载 R3 提醒/售后页面的侧栏菜单：新目录「提醒管理」下「提醒规则」与
// 「提醒记录」，新目录「售后管理」下「工单」与「台账导入」；同时登记
// audit:log:list 的审计日志接口——该接口无前端页面（PRD F20 后端只读），
// 只进 sys_api 与 casbin，不绑菜单，与 1786700020000 处理 lead-follow-up
// GET 的口径一致。只写数据，不建表。
//
// 迁移体在独立会话中执行，原因与 1786700017000 相同。DDL/DML 不包事务，
// 所有写入幂等，判重与复用 1786700028000 的辅助函数（r2Menu/ensureR2Menu/
// seedR2Page/bindR2MenuApis/ensureR2Apis/grantR2Admin，含 parent_id 参与
// 幂等键）；版本记录最后写入，中途失败重跑不会产生重复菜单。
//
// 注册沿用 R1/R2 菜单迁移的框架式 SetVersion（app_code 为空）：这批数据
// 横跨 alert/ticket/audit/ledger 四个模块，不属于单一应用。
//
// 「售后管理」目录 path 取 /aftersales（两子页 /ticket/index 与
// /ledger/import 无共同前缀，目录 path 仅作侧栏分组与路由挂载点，前端
// convertMenus 以子页自身 path 注册路由，无需前缀约束）。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700060000R3Menus)
}

// r3AlertDir「提醒管理」与 r3ServiceDir「售后管理」。sort 与子菜单 sort 均
// 不超过 127（menu-sort-overflow 检查项）；顶层 35/38 排在「云资源管理」(30)
// 与「开发工具」(40) 之间，两值之间留空隙供后续插入。
var (
	r3AlertDir   = r2Menu{title: "提醒管理", menuName: "Alert", path: "/alert", sort: 35}
	r3ServiceDir = r2Menu{title: "售后管理", menuName: "AfterSales", path: "/aftersales", sort: 38}
)

var r3AlertPages = []r2Menu{
	{
		title: "提醒规则", menuName: "AlertRule", path: "/alert/rule", component: "/alert/rule",
		permission: "alert:rule:list", sort: 10,
		apis: []models.SysApi{
			{Title: "提醒规则列表", Path: "/api/v1/alert-rule", Action: "GET"},
			{Title: "新增提醒规则", Path: "/api/v1/alert-rule", Action: "POST"},
			{Title: "修改提醒规则", Path: "/api/v1/alert-rule", Action: "PUT"},
			{Title: "删除提醒规则", Path: "/api/v1/alert-rule", Action: "DELETE"},
		},
	},
	{
		title: "提醒记录", menuName: "AlertRecord", path: "/alert/record", component: "/alert/record",
		permission: "alert:record:list", sort: 20,
		apis: []models.SysApi{
			{Title: "提醒记录列表", Path: "/api/v1/alert-record", Action: "GET"},
			{Title: "认领提醒记录", Path: "/api/v1/alert-record/claim", Action: "PUT"},
		},
	},
}

var r3ServicePages = []r2Menu{
	{
		title: "工单", menuName: "Ticket", path: "/ticket/index", component: "/ticket/index",
		permission: "ticket:ticket:list", sort: 10,
		apis: []models.SysApi{
			{Title: "工单列表", Path: "/api/v1/ticket", Action: "GET"},
			{Title: "工单详情", Path: "/api/v1/ticket/:id", Action: "GET"},
			{Title: "内部代建工单", Path: "/api/v1/ticket", Action: "POST"},
			{Title: "修改工单", Path: "/api/v1/ticket", Action: "PUT"},
			{Title: "工单状态流转", Path: "/api/v1/ticket/status", Action: "PUT"},
			{Title: "指派工单", Path: "/api/v1/ticket/assign", Action: "PUT"},
		},
	},
	{
		title: "台账导入", menuName: "LedgerImport", path: "/ledger/import", component: "/ledger/import",
		permission: "ledger:import:customer", sort: 20,
		apis: []models.SysApi{
			{Title: "客户台账导入", Path: "/api/v1/ledger-import/customer", Action: "POST"},
			{Title: "客户台账模板", Path: "/api/v1/ledger-import/customer/template", Action: "GET"},
			{Title: "合同台账导入", Path: "/api/v1/ledger-import/contract", Action: "POST"},
			{Title: "合同台账模板", Path: "/api/v1/ledger-import/contract/template", Action: "GET"},
			{Title: "云资源台账导入", Path: "/api/v1/ledger-import/resource", Action: "POST"},
			{Title: "云资源台账模板", Path: "/api/v1/ledger-import/resource/template", Action: "GET"},
		},
	},
}

// r3AuditLogApi 审计日志只读列表（audit:log:list）。无前端页面、无所属菜单，
// 只登记 sys_api 并授 casbin；模板下载与对应 POST 同标识（ledger 路由注释）。
var r3AuditLogApi = []models.SysApi{
	{Title: "审计日志列表", Path: "/api/v1/audit-log", Action: "GET"},
}

func _1786700060000R3Menus(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	if err := seedR3Menus(s); err != nil {
		return err
	}
	return s.Create(&common.Migration{Version: version}).Error
}

// seedR3Menus 逐个写入目录与子菜单。admin 角色先查：缺失即报错中止，
// 不写任何数据（与 R2 菜单迁移一致）。
func seedR3Menus(s *gorm.DB) error {
	var admin models.SysRole
	if err := s.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("admin 角色不存在，无法授予菜单权限")
		}
		return err
	}
	adminRoleID := admin.RoleId

	for _, dir := range []struct {
		menu  r2Menu
		pages []r2Menu
	}{
		{r3AlertDir, r3AlertPages},
		{r3ServiceDir, r3ServicePages},
	} {
		dirID, err := ensureR2Menu(s, dir.menu, 0, "")
		if err != nil {
			return err
		}
		if err := grantR2Admin(s, adminRoleID, dirID, nil); err != nil {
			return err
		}
		for _, p := range dir.pages {
			if err := seedR2Page(s, p, dirID, adminRoleID); err != nil {
				return err
			}
		}
	}

	return grantR3ApisOnly(s, r3AuditLogApi, adminRoleID)
}

// grantR3ApisOnly 登记无所属菜单的接口并给 admin 角色授 casbin（不写
// sys_role_menu / sys_menu_api_rule）。判重 SQL 与 grantR2Admin 的 casbin
// 段一致；不复用后者是因为它同时写 sys_role_menu，而这里没有菜单可授。
func grantR3ApisOnly(s *gorm.DB, want []models.SysApi, adminRoleID int) error {
	_ = adminRoleID // casbin 策略按角色键 admin 写，与 grantR2Admin 同口径
	apis, err := ensureR2Apis(s, want)
	if err != nil {
		return err
	}
	for _, a := range apis {
		if err := s.Exec(
			"INSERT INTO casbin_rule (ptype, v0, v1, v2, v3, v4, v5) SELECT 'p', 'admin', ?, ?, '', '', '' WHERE NOT EXISTS (SELECT 1 FROM casbin_rule WHERE ptype='p' AND v0='admin' AND v1=? AND v2=?)",
			a.Path, a.Action, a.Path, a.Action,
		).Error; err != nil {
			return err
		}
	}
	return nil
}
