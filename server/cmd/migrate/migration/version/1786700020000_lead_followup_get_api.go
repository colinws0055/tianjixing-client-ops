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

// 补登记线索跟进时间线的查询接口 GET /api/v1/lead-follow-up：1786700019000 只种了 POST，
// 非 admin 角色会被 Casbin 403。挂到「线索管理」菜单下，并授权给 admin 角色。只写数据，不建表。
//
// 迁移体在独立会话中执行，原因与 1786700019000 相同。所有写入幂等：接口按 path+action 查找，
// 绑定与授权沿用 ensureR1Apis / grantR1Admin 的 NOT EXISTS 判重；版本记录最后写入。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700020000LeadFollowupGetApi)
}

const leadMenuComponent = "/lead/index"

func _1786700020000LeadFollowupGetApi(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	if err := seedLeadFollowupGetApi(s); err != nil {
		return err
	}
	return s.Create(&common.Migration{Version: version}).Error
}

func seedLeadFollowupGetApi(s *gorm.DB) error {
	var menu models.SysMenu
	if err := s.Where("component = ? AND menu_type = ?", leadMenuComponent, "C").First(&menu).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("线索菜单不存在（component=%s），请先执行 1786700019000", leadMenuComponent)
		}
		return err
	}

	var admin models.SysRole
	if err := s.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("admin 角色不存在，无法授予菜单权限")
		}
		return err
	}

	apis, err := ensureR1Apis(s, []models.SysApi{
		{Title: "跟进记录列表", Path: "/api/v1/lead-follow-up", Action: "GET"},
	})
	if err != nil {
		return err
	}
	if err := s.Model(&menu).Association("SysApi").Append(apis); err != nil {
		return err
	}
	return grantR1Admin(s, admin.RoleId, menu.MenuId, apis)
}
