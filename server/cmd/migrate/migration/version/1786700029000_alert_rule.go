package version

import (
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/alert/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建提醒规则表 alert_rule（PRD F16），并写入四类事件的默认规则。
//
// 迁移体使用独立会话，避免迁移框架共享句柄的 Statement 残留。DDL 在
// MySQL 隐式提交，不包事务，写成可重跑：建表先探测、种子逐类按 type
// 查重（只补缺失行，不覆盖管理员修改）、版本记录最后写。
//
// 注册走 ForApp("alert")，版本行落 alert-1786700029000。MySQL 上将
// AutoMigrate 建出的 deleted_at 收紧为 NOT NULL DEFAULT 0，与其余业务表
// 同形；SQLite 的整型标记列无需此方言 DDL。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("alert").SetVersion(migration.GetFilename(fileName), _1786700029000AlertRule)
}

// 由本迁移建成的表。schema_coverage_test 据此确认它已有迁移保证。
var alertRuleTables = []string{"alert_rule"}

// alertRuleSeeds 的 Days 与 CRUD 一样采用严格递增顺序，保证默认规则
// 原样编辑也能通过 ValidateDays 校验。
var alertRuleSeeds = []models.AlertRule{
	{Type: models.TypeResourceExpire, Days: "[1,7,30]", UsageThreshold: 0, Webhook: "", Status: models.RuleStatusEnabled},
	{Type: models.TypeUsageThreshold, Days: "[0]", UsageThreshold: 1000, Webhook: "", Status: models.RuleStatusEnabled},
	{Type: models.TypeAkExpire, Days: "[1,7,30]", UsageThreshold: 0, Webhook: "", Status: models.RuleStatusEnabled},
	{Type: models.TypeAnnualFeeExpire, Days: "[1,7,30]", UsageThreshold: 0, Webhook: "", Status: models.RuleStatusEnabled},
}

func _1786700029000AlertRule(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	if !migrator.HasTable(&models.AlertRule{}) {
		if err := migrator.AutoMigrate(new(models.AlertRule)); err != nil {
			return err
		}
	}
	if s.Dialector.Name() == "mysql" {
		// 幂等：列已是目标定义时 MODIFY 无害，失败重试路径重跑不报错。
		for _, table := range alertRuleTables {
			if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
				return err
			}
		}
	}

	// 种子幂等：按 type 查重，只插入缺失事件，重跑不产生重复行。
	for i := range alertRuleSeeds {
		seed := alertRuleSeeds[i]
		var count int64
		if err := s.Model(&models.AlertRule{}).Where("type = ?", seed.Type).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := s.Create(&seed).Error; err != nil {
				return err
			}
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
