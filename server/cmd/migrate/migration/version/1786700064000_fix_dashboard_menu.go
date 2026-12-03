package version

import (
	"errors"
	"fmt"
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 修正 1786700063000 种错的「工作台」菜单：当时把页面菜单写成了目录
// （menu_type=M、component=Layout——ensureR2Menu 的 component 参数传了
// 空串导致），前端 convertMenus 不会为目录注册路由，访问 /dashboard 404。
//
// 修正口径：menu_type 改 C、component 改 /dashboard/index（与前端
// views/dashboard/index.vue 对应）、补 permission（dashboard 首页本身
// 无独立接口，权限标识仅作菜单占位）。已执行迁移不可修改，只能新增
// 本迁移修正；幂等：按 path=/dashboard AND menu_type 定位，已是 C 型
// 则跳过。
//
// sort=1 与 menuName=Dashboard（keep-alive 依赖的 name 一致性）保持不变。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700064000FixDashboardMenu)
}

func _1786700064000FixDashboardMenu(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})

	var menuID int
	if err := s.Raw(
		"SELECT menu_id FROM sys_menu WHERE path = ? AND deleted_at = 0 LIMIT 1", "/dashboard",
	).Scan(&menuID).Error; err != nil {
		return err
	}
	if menuID == 0 {
		return fmt.Errorf("工作台菜单不存在（path=/dashboard），请先执行 1786700063000")
	}

	// 已是 C 型则无需修正（可重跑）
	var menuType string
	if err := s.Raw(
		"SELECT menu_type FROM sys_menu WHERE menu_id = ?", menuID,
	).Scan(&menuType).Error; err != nil {
		return err
	}
	if menuType == "C" {
		return s.Create(&common.Migration{Version: version}).Error
	}

	if err := s.Exec(
		"UPDATE sys_menu SET menu_type = 'C', component = '/dashboard/index', permission = 'dashboard:view' WHERE menu_id = ?",
		menuID,
	).Error; err != nil {
		return err
	}

	if err := s.Exec(
		"SELECT 1 FROM sys_menu WHERE menu_id = ? AND menu_type = 'C' AND component = '/dashboard/index'",
		menuID,
	).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("工作台菜单修正校验失败：更新后仍非 C 型页面")
		}
		return err
	}

	return s.Create(&common.Migration{Version: version}).Error
}
