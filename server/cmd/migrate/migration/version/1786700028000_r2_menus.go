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

// 挂载 R2 售中/云资源页面的侧栏菜单：「客户管理」目录下新增「清单模板」，
// 新目录「云资源管理」下「云账号」与「云资源」；同时给 R1 建的「项目管理」页
// 补绑清单项维护与收集链接接口（R2 前该页已调用其中的检查项列表）。
// 只写数据，不建表。
//
// 迁移体在独立会话中执行，原因与 1786700017000 相同。DDL/DML 不包事务，
// 所有写入幂等：菜单按 component+menu_type+parent_id（目录按
// path+menu_type+parent_id）查找——比 R1 的 component+menu_type 多了
// parent_id 参与，防止同名组件挂不同父级时被误复用（R1 移交项）；接口按
// path+action 查找，绑定与授权用 NOT EXISTS 防重；版本记录最后写入，
// 中途失败重跑不会产生重复菜单。
//
// 注册沿用 R1 菜单迁移 1786700019000 的框架式 SetVersion（app_code 为空）：
// 这批菜单横跨 checklist/collect/cloud/crm 四个模块，不属于单一应用，
// ForApp 的任何取值都会歪曲归属。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700028000R2Menus)
}

// r2Menu 是一个菜单页及其调用的接口。目录（component 为空）只建菜单行，不绑接口。
type r2Menu struct {
	title      string
	menuName   string
	path       string
	component  string
	permission string
	sort       int
	apis       []models.SysApi
}

// r2CloudDir 是「云资源管理」目录。sort 与子菜单 sort 均不超过 127
// （menu-sort-overflow 检查项）；顶层 sort=30 排在「客户管理」(10) 与
// 「开发工具」(40) 之间。
var r2CloudDir = r2Menu{title: "云资源管理", menuName: "Cloud", path: "/cloud", sort: 30}

// r2CrmPages 挂在 R1 建的「客户管理」目录下，sort 接 R1 四页（10–40）之后。
var r2CrmPages = []r2Menu{
	{
		title: "清单模板", menuName: "ChecklistTemplate", path: "/checklist/template", component: "/checklist/template",
		permission: "checklist:template:list", sort: 50,
		apis: []models.SysApi{
			{Title: "清单模板列表", Path: "/api/v1/checklist-template", Action: "GET"},
			{Title: "新增清单模板项", Path: "/api/v1/checklist-template", Action: "POST"},
			{Title: "修改清单模板项", Path: "/api/v1/checklist-template", Action: "PUT"},
			{Title: "删除清单模板项", Path: "/api/v1/checklist-template", Action: "DELETE"},
		},
	},
}

var r2CloudPages = []r2Menu{
	{
		title: "云账号", menuName: "CloudAccount", path: "/cloud/account", component: "/cloud/account",
		permission: "cloud:account:list", sort: 10,
		apis: []models.SysApi{
			{Title: "云账号列表", Path: "/api/v1/cloud-account", Action: "GET"},
			{Title: "云账号详情", Path: "/api/v1/cloud-account/:id", Action: "GET"},
			{Title: "新增云账号", Path: "/api/v1/cloud-account", Action: "POST"},
			{Title: "修改云账号", Path: "/api/v1/cloud-account", Action: "PUT"},
			{Title: "删除云账号", Path: "/api/v1/cloud-account", Action: "DELETE"},
		},
	},
	{
		title: "云资源", menuName: "CloudResource", path: "/cloud/resource", component: "/cloud/resource",
		permission: "cloud:resource:list", sort: 20,
		apis: []models.SysApi{
			{Title: "云资源列表", Path: "/api/v1/cloud-resource", Action: "GET"},
			{Title: "设置云资源售价", Path: "/api/v1/cloud-resource/price", Action: "PUT"},
		},
	},
}

// r2ProjectComponent 定位 R1 建的「项目管理」页，r2ProjectApis 是 R2 给它
// 补绑的接口：清单项手工维护（F9）与内部代录上传（F10）、收集链接管理（F10）。
// 「检查项列表」与 R1 已登记的同一 path+action，ensureR2Apis 幂等复用。
const r2ProjectComponent = "/project/index"

var r2ProjectApis = []models.SysApi{
	{Title: "检查项列表", Path: "/api/v1/checklist-item", Action: "GET"},
	{Title: "新增检查项", Path: "/api/v1/checklist-item", Action: "POST"},
	{Title: "修改检查项", Path: "/api/v1/checklist-item", Action: "PUT"},
	{Title: "删除检查项", Path: "/api/v1/checklist-item", Action: "DELETE"},
	{Title: "确认检查项", Path: "/api/v1/checklist-item/confirm", Action: "PUT"},
	{Title: "上传检查项材料", Path: "/api/v1/checklist-item/:id/file", Action: "POST"},
	{Title: "收集链接列表", Path: "/api/v1/collect-link", Action: "GET"},
	{Title: "创建收集链接", Path: "/api/v1/collect-link", Action: "POST"},
	{Title: "撤销收集链接", Path: "/api/v1/collect-link/revoke", Action: "PUT"},
}

func _1786700028000R2Menus(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	if err := seedR2Menus(s); err != nil {
		return err
	}
	return s.Create(&common.Migration{Version: version}).Error
}

// seedR2Menus 逐个写入目录与子菜单。admin 角色先查：缺失即报错中止，
// 不写任何数据（R1 修复 415817d 的行为，且提前到入口处）。
func seedR2Menus(s *gorm.DB) error {
	var admin models.SysRole
	if err := s.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("admin 角色不存在，无法授予菜单权限")
		}
		return err
	}
	adminRoleID := admin.RoleId

	// 「客户管理」目录是 R1 建的，只定位不新建。
	crmDirID, err := findR2MenuID(s, r2Menu{path: "/crm"}, 0, "", "M")
	if err != nil {
		return fmt.Errorf("定位「客户管理」目录失败（依赖 R1 菜单迁移 1786700019000）: %w", err)
	}
	for _, p := range r2CrmPages {
		if err := seedR2Page(s, p, crmDirID, adminRoleID); err != nil {
			return err
		}
	}

	cloudDirID, err := ensureR2Menu(s, r2CloudDir, 0, "")
	if err != nil {
		return err
	}
	if err := grantR2Admin(s, adminRoleID, cloudDirID, nil); err != nil {
		return err
	}
	for _, p := range r2CloudPages {
		if err := seedR2Page(s, p, cloudDirID, adminRoleID); err != nil {
			return err
		}
	}

	// 「项目管理」页（R1 建）补绑清单项与收集链接接口。
	projectID, err := findR2MenuID(s, r2Menu{}, crmDirID, r2ProjectComponent, "C")
	if err != nil {
		return fmt.Errorf("定位「项目管理」菜单失败（依赖 R1 菜单迁移 1786700019000）: %w", err)
	}
	if err := bindR2MenuApis(s, projectID, r2ProjectApis, adminRoleID); err != nil {
		return err
	}
	return nil
}

// seedR2Page 建菜单、登记接口、绑定并授权，一步到位。
func seedR2Page(s *gorm.DB, p r2Menu, parentID, adminRoleID int) error {
	menuID, err := ensureR2Menu(s, p, parentID, p.component)
	if err != nil {
		return err
	}
	return bindR2MenuApis(s, menuID, p.apis, adminRoleID)
}

// bindR2MenuApis 登记接口、绑到菜单、给 admin 角色授权。
func bindR2MenuApis(s *gorm.DB, menuID int, want []models.SysApi, adminRoleID int) error {
	apis, err := ensureR2Apis(s, want)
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
	return grantR2Admin(s, adminRoleID, menuID, apis)
}

// ensureR2Menu 页面菜单按 component+menu_type+parent_id 查找，目录按
// path+menu_type+parent_id 查找——parent_id 参与幂等键判定，防同名组件
// 挂不同父级时被误复用（R1 移交项的修正，R1 只按 component+menu_type）。
// 缺则新建并写入物化路径。
func ensureR2Menu(s *gorm.DB, m r2Menu, parentID int, component string) (int, error) {
	menuType := "C"
	if component == "" {
		menuType = "M"
	}
	id, err := findR2MenuID(s, m, parentID, component, menuType)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}

	menu := models.SysMenu{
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

// findR2MenuID 按自然键定位菜单，不创建。页面按 component、目录按 path，
// 均要求 menu_type 与 parent_id 同时匹配；命中多行说明库内已有歧义数据，
// 报错而非任取一行。
func findR2MenuID(s *gorm.DB, m r2Menu, parentID int, component, menuType string) (int, error) {
	var menus []models.SysMenu
	var query *gorm.DB
	if component != "" {
		query = s.Where("component = ? AND menu_type = ? AND parent_id = ?", component, menuType, parentID)
	} else {
		query = s.Where("path = ? AND menu_type = ? AND parent_id = ?", m.path, menuType, parentID)
	}
	if err := query.Find(&menus).Error; err != nil {
		return 0, err
	}
	switch len(menus) {
	case 1:
		return menus[0].MenuId, nil
	case 0:
		return 0, gorm.ErrRecordNotFound
	default:
		return 0, fmt.Errorf("菜单定位到 %d 行（component=%q path=%q menu_type=%q parent_id=%d），库内存在歧义数据", len(menus), component, m.path, menuType, parentID)
	}
}

// ensureR2Apis 按 path+action 查找接口登记，缺则新建为业务接口
//（与 1786700008000 的唯一索引 uk_sys_api_app_path_action_del 在
// app_code='' 域上的判定一致）。
func ensureR2Apis(s *gorm.DB, want []models.SysApi) ([]models.SysApi, error) {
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

// grantR2Admin 给 admin 角色写 sys_role_menu 与 casbin_rule，判重方式与
// grantR1Admin 一致（NOT EXISTS）。apis 为 nil 时只授菜单（目录）。
func grantR2Admin(s *gorm.DB, roleID, menuID int, apis []models.SysApi) error {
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
