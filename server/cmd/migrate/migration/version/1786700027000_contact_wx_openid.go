package version

import (
	"runtime"

	"gorm.io/gorm"

	customermodels "tianjixing/client-ops/app/customer/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// customer_contact 加 wx_openid 列与含 deleted_at 的唯一索引
//（微信小程序登录绑定，R2-6，PRD F11 登录）。
//
// 迁移体在独立会话中执行，原因与 1786700023000 相同：迁移框架传入的
// db 句柄被同进程所有迁移共享，Session(NewDB: true) 让会话句柄每次链式
// 调用克隆 Statement。DDL 在 MySQL 隐式提交，不包事务，写成可重跑：
// 补列用 AutoMigrate（已有表只补缺失的列与索引）、索引先探测后建，
// 版本记录最后写。
//
// 注册走 ForApp("customer")，版本行落 customer-1786700027000。
//
// 唯一索引列组合 (wx_openid, deleted_at)，结构照抄 1786700017000 的
// phone 索引先例：活行 deleted_at 恒为 0，同一个 openid 在活行上至多
// 一份；软删后行的 deleted_at 变为互不相同的毫秒标记，不占用 openid。
// 未绑定行落 NULL 而不是空串：MySQL/SQLite 的唯一索引都把 NULL 视为
// 互不相等，任意多个未绑定行才能共存（同 sys_menu.SeedCode 的处理，
// 该索引由迁移建而非模型 tag，理由见 sys_menu.go 注释——tag 无法表达
// 与内嵌 ModelTime 的组合索引）。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("customer").SetVersion(migration.GetFilename(fileName), _1786700027000ContactWxOpenid)
}

func _1786700027000ContactWxOpenid(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	// 已有表只补缺失的列与索引（模型 tag 里的普通查询索引一并补齐）。
	if err := migrator.AutoMigrate(new(customermodels.CustomerContact)); err != nil {
		return err
	}
	// 幂等：已建则跳过。探测键用索引名字面量（不来自模型 tag，见头注释）。
	if !migrator.HasIndex(&customermodels.CustomerContact{}, "uk_customer_contact_wx_openid") {
		if err := s.Exec(
			"CREATE UNIQUE INDEX uk_customer_contact_wx_openid ON customer_contact (wx_openid, deleted_at)",
		).Error; err != nil {
			return err
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
