package version

import (
	"errors"
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// R3 代码审查修复的授权调整（一个迁移做完两件事）：
//
//   - I4：撤销 R3-M（1786700060000）给 alert-rule DELETE 登记的 sys_api
//     行、菜单绑定与 admin casbin 授权。四类提醒规则是固定集合，软删行
//     占据 type 唯一索引会让同类型规则无法重建；后端已移除 DELETE 路由，
//     授权残留只会让前端调到 404。幂等：各表存在才删，不存在即跳过
//     （新库首跑 R3-M 后紧跟本迁移，删除会实际生效一次；两步都已跑过的
//     库重跑本迁移为 no-op）。
//   - I5：登记内部工单备注 POST /api/v1/ticket/:id/comment（权限标识
//     ticket:ticket:comment），绑到 R3-M 建的「工单」菜单并授 admin——
//     与 R3-M 的工单六接口同口径。
//
// 只写数据，不建表。迁移体在独立会话中执行，与 1786700060000 同因：
// DDL/DML 不包事务，所有写入幂等；版本记录最后写入，中途失败重跑不重复。
// 注册沿用框架式 SetVersion（app_code 为空）：横跨 alert/ticket 两模块。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700061000AlertRuleNoDelete)
}

// r3FixAlertRuleDeleteApi 与 1786700060000 中登记的行逐字一致（定位用）。
var r3FixAlertRuleDeleteApi = models.SysApi{Path: "/api/v1/alert-rule", Action: "DELETE"}

// r3FixTicketCommentApi 新登记的内部备注接口。
var r3FixTicketCommentApi = models.SysApi{
	Title: "工单内部备注", Path: "/api/v1/ticket/:id/comment", Action: "POST",
}

// r3FixTicketComponent 定位 R3-M 建的「工单」页面菜单（comment 绑到这里）。
const r3FixTicketComponent = "/ticket/index"

func _1786700061000AlertRuleNoDelete(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	if err := applyR3Fixes(s); err != nil {
		return err
	}
	return s.Create(&common.Migration{Version: version}).Error
}

func applyR3Fixes(s *gorm.DB) error {
	// I4：撤销 alert-rule DELETE 的三处痕迹。各步存在才删，库内没有该行
	// （如全新库只跑了压缩后的种子）时静默跳过。
	if err := revokeAlertRuleDelete(s); err != nil {
		return err
	}
	// I5：登记并授权工单备注接口（与 R3-M 的 bindR2MenuApis 同口径）。
	return seedTicketCommentApi(s)
}

// revokeAlertRuleDelete 按 path+action 定位 sys_api 行，存在则同步删除
// casbin 授权与菜单绑定（物理删），sys_api 行本身按 ModelTime 软删——
// 运行时所有查询自动不可见，且 uk_sys_api_app_path_action_del 唯一索引
// 含 deleted_at，不阻塞将来同 path+action 重建。不存在（含已软删）直接返回。
func revokeAlertRuleDelete(s *gorm.DB) error {
	var api models.SysApi
	err := s.Where("path = ? AND action = ?", r3FixAlertRuleDeleteApi.Path, r3FixAlertRuleDeleteApi.Action).First(&api).Error
	if err != nil {
		// 含 ErrRecordNotFound 与「已被软删」两种情况：均无事可做。
		// First 的默认查询排除软删行，二次运行会走到这里。
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if err := s.Exec(
		"DELETE FROM casbin_rule WHERE ptype = 'p' AND v1 = ? AND v2 = ?",
		api.Path, api.Action,
	).Error; err != nil {
		return err
	}
	if err := s.Exec(
		"DELETE FROM sys_menu_api_rule WHERE sys_api_id = ?", api.Id,
	).Error; err != nil {
		return err
	}
	// sys_api 带 ModelTime：Delete 走软删（毫秒标记），运行时不可见。
	return s.Delete(&models.SysApi{}, api.Id).Error
}

// seedTicketCommentApi 登记备注接口、绑到「工单」菜单、授 admin 角色
// （ensureR2Apis/grantR2Admin/bindR2MenuApis 均为幂等实现，复用之）。
// admin 角色、「售后管理」目录或「工单」菜单缺失时报错中止（依赖
// R3-M 已跑），不写任何数据。
func seedTicketCommentApi(s *gorm.DB) error {
	var admin models.SysRole
	if err := s.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("admin 角色不存在，无法授予工单备注权限（依赖 1786700060000）")
		}
		return err
	}
	// 「工单」页挂在 R3-M 建的「售后管理」目录下，parent_id 参与定位
	// （findR2MenuID 的幂等口径）。
	dirID, err := findR2MenuID(s, r2Menu{path: "/aftersales"}, 0, "", "M")
	if err != nil {
		return errors.New("定位「售后管理」目录失败（依赖 1786700060000）: " + err.Error())
	}
	menuID, err := findR2MenuID(s, r2Menu{}, dirID, r3FixTicketComponent, "C")
	if err != nil {
		return errors.New("定位「工单」菜单失败（依赖 1786700060000）: " + err.Error())
	}
	return bindR2MenuApis(s, menuID, []models.SysApi{r3FixTicketCommentApi}, admin.RoleId)
}
