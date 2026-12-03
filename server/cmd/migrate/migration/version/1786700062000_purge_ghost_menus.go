package version

import (
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 清理幽灵菜单：17 个菜单的 component 指向前端已裁剪的页面（系统管理类
// sys-api/sys-role/sys-menu/sys-dept/sys-post/dict/sys-config、日志、定时
// 任务、服务监控、开发工具四件套、以及隐藏菜单字典数据/代码生成修改/登录
// 日志/操作日志/schedule-log），点击只会落到 404 兜底页。底座裁剪时页面被
// 删、菜单种子未同步清理的残留（2026-11-15 白屏事故排查时连带发现，见
// docs/plans/2026-11-15-admin-blank-page-fix-plan.md）。
//
// 删除语义：菜单行走 GORM 软删（ModelTime.DeletedAt 为 soft_delete 毫秒
// 值），deleted_at 置位后 GetSysMenuByRoleName 等查询自动过滤，菜单管理
// 界面同样查不到。不做 Unscoped 硬删——与库中其余删除路径的语义保持一致。
//
// Casbin 策略只清「解绑后不再被任何存活菜单绑定」的 API：同一个 API 完全
// 可能同时绑定幽灵菜单与存活菜单（如用户管理相关接口），无条件按
// (path, action) 删会把存活菜单的权限一并误删。
//
// 空目录回收：清完子菜单后不剩任何子菜单的父目录（/log 的 component 自身
// 就是幽灵页面；/dev-tools、/schedule、/sys-tools 整组页面菜单全为幽灵；
// /admin、/crm 仍保有子菜单故保留）。
//
// 幂等：全部按 component/path 匹配删除，软删行不再被查询命中，重跑零命中；
// 版本记录最后写入。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700062000PurgeGhostMenus)
}

// ghostMenuComponents：前端 views 目录无对应 .vue 的 component 值清单。
var ghostMenuComponents = []string{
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
	// 不可见但同样指向已删页面的菜单，一并清理（convertMenus 按 visible
	// 跳过它们，留着只是菜单管理里的死行）。
	"/admin/dict/data",
	"/dev-tools/gen/editTable",
	// 首版清单遗漏的三处（实跑本地库核对补上）：
	"/admin/sys-login-log/index",
	"/admin/sys-oper-log/index",
	"/schedule/log",
}

// ghostDirPaths：清完子菜单后不再有任何子菜单的目录。/log 的 component
// 自身就是幽灵页面；/dev-tools 四个页面菜单全部是幽灵；/schedule 与
// /sys-tools 仅剩的子菜单（/schedule/log、/sys-tools/monitor）被清后同空。
var ghostDirPaths = []string{"/log", "/dev-tools", "/schedule", "/sys-tools"}

func _1786700062000PurgeGhostMenus(db *gorm.DB, version string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 1. 圈定幽灵菜单（含按 component 匹配的页面/按钮，与按 path 圈定
		//    的目录）。软删作用域自动排除历史已删行。
		var ghostIDs []int
		if err := tx.Model(&models.SysMenu{}).
			Where("component IN ?", ghostMenuComponents).
			Or("path IN ?", ghostDirPaths).
			Pluck("menu_id", &ghostIDs).Error; err != nil {
			return err
		}

		if len(ghostIDs) > 0 {
			// 2. 收集幽灵菜单绑定的 API，随后解绑全部幽灵绑定。
			var apiIDs []int
			if err := tx.Table("sys_menu_api_rule").
				Where("sys_menu_menu_id IN ?", ghostIDs).
				Pluck("sys_api_id", &apiIDs).Error; err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_menu_menu_id IN ?", ghostIDs).Error; err != nil {
				return err
			}

			// 3. 只删「解绑后不再被任何存活菜单绑定」的 API 的 Casbin 策略。
			//    共用 API（幽灵与存活菜单都绑定的）策略必须保留，否则存活
			//    菜单对应的接口鉴权失败。策略按 (path, action) 存于
			//    casbin_rule，与绑定行无关，与 1786700002000 同口径。
			if len(apiIDs) > 0 {
				type apiPathAction struct {
					Path   string
					Action string
				}
				var pas []apiPathAction
				if err := tx.Raw(`
					SELECT a.path, a.action
					FROM sys_api a
					WHERE a.id IN ?
					  AND NOT EXISTS (
					    SELECT 1 FROM sys_menu_api_rule r WHERE r.sys_api_id = a.id
					  )`, apiIDs).Scan(&pas).Error; err != nil {
					return err
				}
				for _, pa := range pas {
					if err := tx.Exec(
						"DELETE FROM casbin_rule WHERE ptype = 'p' AND v1 = ? AND v2 = ?",
						pa.Path, pa.Action,
					).Error; err != nil {
						return err
					}
				}
			}

			// 4. 清角色-菜单关联，软删菜单行。
			if err := tx.Exec("DELETE FROM sys_role_menu WHERE menu_id IN ?", ghostIDs).Error; err != nil {
				return err
			}
			if err := tx.Where("menu_id IN ?", ghostIDs).Delete(&models.SysMenu{}).Error; err != nil {
				return err
			}
		}

		// 5. 回收空目录：清完子菜单后 parent 下一个子菜单都不剩的目录。
		//    仅回收本迁移认领的 ghostDirPaths，不做通用推断——通用推断会
		//    把「目录暂时没配子菜单」也当成幽灵，超出本迁移的授权范围。
		for _, dirPath := range ghostDirPaths {
			var dir models.SysMenu
			if err := tx.Where("path = ? AND menu_type = ?", dirPath, "M").First(&dir).Error; err != nil {
				continue // 已不存在（首跑就被步骤 1 删掉，或本库本就没有）
			}
			var childN int64
			if err := tx.Model(&models.SysMenu{}).
				Where("parent_id = ?", dir.MenuId).
				Count(&childN).Error; err != nil {
				return err
			}
			if childN == 0 {
				if err := tx.Exec("DELETE FROM sys_role_menu WHERE menu_id = ?", dir.MenuId).Error; err != nil {
					return err
				}
				if err := tx.Delete(&dir).Error; err != nil {
					return err
				}
			}
		}

		return tx.Create(&common.Migration{Version: version}).Error
	})
}
