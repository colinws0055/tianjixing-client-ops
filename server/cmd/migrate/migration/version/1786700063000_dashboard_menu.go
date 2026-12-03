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

// 新增登录后首页「工作台」菜单（顶级 C 页，不挂目录）。
//
// 工作台数据全部来自既有列表接口（线索统计/项目/工单/提醒记录的 GET），
// 不新增任何后端接口，因此本迁移不写 sys_api，casbin 也不加策略——
// 页面能否访问跟随既有菜单权限（lead/project/ticket/alert-record 的 list）。
// 菜单本身授给 admin 角色（与其他页面一致），非 admin 角色由管理员自行勾选。
//
// sort=1 排在所有目录之前（侧栏第一位）；menuName Dashboard 与前端组件
// defineOptions name 保持一致（menu-name-mismatch 检查项，keep-alive 依赖）。
// 复用 1786700028000 的幂等辅助函数，写入可重跑。
//
// 注册沿用框架式 SetVersion（app_code 为空），与 R1/R2/R3 菜单迁移一致。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700063000DashboardMenu)
}

var dashboardMenu = r2Menu{
	title: "工作台", menuName: "Dashboard", path: "/dashboard", component: "/dashboard/index", sort: 1,
}

func _1786700063000DashboardMenu(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})

	var admin models.SysRole
	if err := s.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("admin 角色不存在，无法授予菜单权限")
		}
		return err
	}

	// 顶级菜单（parent_id=0），无绑定接口：工作台的数据接口权限由
	// 各业务菜单自身的 list 权限覆盖
	menuID, err := ensureR2Menu(s, dashboardMenu, 0, "")
	if err != nil {
		return err
	}
	if err := grantR2Admin(s, admin.RoleId, menuID, nil); err != nil {
		return err
	}

	return s.Create(&common.Migration{Version: version}).Error
}
