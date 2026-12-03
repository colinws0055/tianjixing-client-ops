package version

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 挂载 R1 售前/售中页面的侧栏菜单：「客户管理」目录下四个子菜单，并登记页面调用的接口、
// 绑定到对应菜单，授权给 admin 角色。只写数据，不建表。
//
// 迁移体在独立会话中执行，原因与 1786700017000 相同。DDL/DML 不包事务，所有写入幂等：
// 菜单按 component/path 查找，接口按 path+action 查找，绑定与授权用 NOT EXISTS 防重；
// 版本记录最后写入，中途失败重跑不会产生重复菜单。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700019000R1Menus)
}

// r1Menu 是一个菜单页及其调用的接口。目录（component 为空）只建菜单行，不绑接口。
type r1Menu struct {
	title      string
	menuName   string
	path       string
	component  string
	permission string
	sort       int
	apis       []models.SysApi
}

// r1Dir 是「客户管理」目录。其 sort 与子菜单 sort 均不超过 127（menu-sort-overflow 检查项）。
var r1Dir = r1Menu{title: "客户管理", menuName: "Crm", path: "/crm", sort: 10}

var r1Pages = []r1Menu{
	{
		title: "线索管理", menuName: "CrmLead", path: "/crm/lead", component: "/lead/index",
		permission: "crm:lead:list", sort: 10,
		apis: []models.SysApi{
			{Title: "线索列表", Path: "/api/v1/lead", Action: "GET"},
			{Title: "线索来源统计", Path: "/api/v1/lead/stats", Action: "GET"},
			{Title: "线索导入模板", Path: "/api/v1/lead/import/template", Action: "GET"},
			{Title: "线索导入", Path: "/api/v1/lead/import", Action: "POST"},
			{Title: "线索详情", Path: "/api/v1/lead/:id", Action: "GET"},
			{Title: "新增线索", Path: "/api/v1/lead", Action: "POST"},
			{Title: "线索合并", Path: "/api/v1/lead/merge", Action: "POST"},
			{Title: "修改线索", Path: "/api/v1/lead", Action: "PUT"},
			{Title: "删除线索", Path: "/api/v1/lead", Action: "DELETE"},
			{Title: "新增跟进记录", Path: "/api/v1/lead-follow-up", Action: "POST"},
		},
	},
	{
		title: "客户档案", menuName: "CrmCustomer", path: "/crm/customer", component: "/customer/index",
		permission: "crm:customer:list", sort: 20,
		apis: []models.SysApi{
			{Title: "客户列表", Path: "/api/v1/customer", Action: "GET"},
			{Title: "客户详情", Path: "/api/v1/customer/:id", Action: "GET"},
			{Title: "新增客户", Path: "/api/v1/customer", Action: "POST"},
			{Title: "修改客户", Path: "/api/v1/customer", Action: "PUT"},
			{Title: "删除客户", Path: "/api/v1/customer", Action: "DELETE"},
			{Title: "线索转客户", Path: "/api/v1/customer/convert", Action: "POST"},
			{Title: "联系人列表", Path: "/api/v1/customer-contact", Action: "GET"},
			{Title: "新增联系人", Path: "/api/v1/customer-contact", Action: "POST"},
			{Title: "修改联系人", Path: "/api/v1/customer-contact", Action: "PUT"},
			{Title: "删除联系人", Path: "/api/v1/customer-contact", Action: "DELETE"},
			{Title: "客户时间线列表", Path: "/api/v1/customer-timeline", Action: "GET"},
		},
	},
	{
		title: "合同登记", menuName: "CrmContract", path: "/crm/contract", component: "/contract/index",
		permission: "crm:contract:list", sort: 30,
		apis: []models.SysApi{
			{Title: "合同列表", Path: "/api/v1/contract", Action: "GET"},
			{Title: "合同详情", Path: "/api/v1/contract/:id", Action: "GET"},
			{Title: "新增合同", Path: "/api/v1/contract", Action: "POST"},
			{Title: "修改合同", Path: "/api/v1/contract", Action: "PUT"},
			{Title: "删除合同", Path: "/api/v1/contract", Action: "DELETE"},
		},
	},
	{
		title: "项目管理", menuName: "CrmProject", path: "/crm/project", component: "/project/index",
		permission: "crm:project:list", sort: 40,
		apis: []models.SysApi{
			{Title: "项目列表", Path: "/api/v1/project", Action: "GET"},
			{Title: "项目详情", Path: "/api/v1/project/:id", Action: "GET"},
			{Title: "新增项目", Path: "/api/v1/project", Action: "POST"},
			{Title: "修改项目", Path: "/api/v1/project", Action: "PUT"},
			{Title: "修改项目状态", Path: "/api/v1/project/status", Action: "PUT"},
			{Title: "删除项目", Path: "/api/v1/project", Action: "DELETE"},
			{Title: "仓库信息列表", Path: "/api/v1/repo-info", Action: "GET"},
			{Title: "新增仓库信息", Path: "/api/v1/repo-info", Action: "POST"},
			{Title: "修改仓库信息", Path: "/api/v1/repo-info", Action: "PUT"},
			{Title: "删除仓库信息", Path: "/api/v1/repo-info", Action: "DELETE"},
			{Title: "检查项列表", Path: "/api/v1/checklist-item", Action: "GET"},
		},
	},
}

func _1786700019000R1Menus(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	if err := seedR1Menus(s); err != nil {
		return err
	}
	return s.Create(&common.Migration{Version: version}).Error
}

// seedR1Menus 逐个写入目录与子菜单。每一步先查是否已存在，存在则复用，保证可重跑。
func seedR1Menus(s *gorm.DB) error {
	dirID, err := ensureR1Menu(s, r1Dir, 0, "")
	if err != nil {
		return err
	}
	var admin models.SysRole
	if err := s.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("admin 角色不存在，无法授予菜单权限")
		}
		return err
	}
	adminRoleID := admin.RoleId

	for _, p := range r1Pages {
		menuID, err := ensureR1Menu(s, p, dirID, p.component)
		if err != nil {
			return err
		}
		apis, err := ensureR1Apis(s, p.apis)
		if err != nil {
			return err
		}
		var menu models.SysMenu
		if err := s.First(&menu, menuID).Error; err != nil {
			return err
		}
		if err := s.Model(&menu).Association("SysApi").Append(apis); err != nil {
			return err
		}
		if adminRoleID != 0 {
			if err := grantR1Admin(s, adminRoleID, menuID, apis); err != nil {
				return err
			}
		}
	}
	return nil
}

// ensureR1Menu 页面菜单按 component 查找，目录按 path 且类型 M 查找；缺则新建并写入物化路径。
func ensureR1Menu(s *gorm.DB, m r1Menu, parentID int, component string) (int, error) {
	menuType := "M"
	if component != "" {
		menuType = "C"
	}

	var menu models.SysMenu
	query := s.Where("path = ? AND menu_type = ?", m.path, menuType)
	if component != "" {
		query = s.Where("component = ? AND menu_type = ?", component, menuType)
	}
	err := query.First(&menu).Error
	if err == nil {
		return menu.MenuId, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}

	menu = models.SysMenu{
		MenuName:   m.menuName,
		Title:      m.title,
		Icon:       "user",
		Path:       m.path,
		MenuType:   menuType,
		Action:     "无",
		Permission: m.permission,
		ParentId:   parentID,
		Component:  component,
		Sort:       m.sort,
		Visible:    "0",
		IsFrame:    "0",
	}
	if component == "" {
		menu.Component = "Layout"
		menu.Permission = ""
	}
	if err := s.Create(&menu).Error; err != nil {
		return 0, err
	}
	paths := "/0/" + strconv.Itoa(menu.MenuId)
	if parentID != 0 {
		var parent models.SysMenu
		if err := s.First(&parent, parentID).Error; err != nil {
			return 0, err
		}
		paths = parent.Paths + "/" + strconv.Itoa(menu.MenuId)
	}
	if err := s.Model(&menu).Update("paths", paths).Error; err != nil {
		return 0, err
	}
	return menu.MenuId, nil
}

// ensureR1Apis 按 path+action 查找接口登记，缺则新建为业务接口。
func ensureR1Apis(s *gorm.DB, want []models.SysApi) ([]models.SysApi, error) {
	apis := make([]models.SysApi, 0, len(want))
	for _, w := range want {
		var api models.SysApi
		err := s.Where("path = ? AND action = ?", w.Path, w.Action).First(&api).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			api = w
			api.Type = "BUS"
			err = s.Create(&api).Error
		}
		if err != nil {
			return nil, err
		}
		apis = append(apis, api)
	}
	return apis, nil
}

// grantR1Admin 给 admin 角色写 sys_role_menu 与 casbin_rule，与 grantToAdminRole 的判重方式一致。
func grantR1Admin(s *gorm.DB, roleID, menuID int, apis []models.SysApi) error {
	if err := s.Exec(
		"INSERT INTO sys_role_menu (role_id, menu_id) SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM sys_role_menu WHERE role_id = ? AND menu_id = ?)",
		roleID, menuID, roleID, menuID,
	).Error; err != nil {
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
