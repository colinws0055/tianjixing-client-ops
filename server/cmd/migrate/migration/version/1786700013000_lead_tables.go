package version

import (
	"runtime"

	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"gorm.io/gorm"

	leadmodels "tianjixing/client-ops/app/lead/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建线索与跟进记录两张表。
//
// 1786700003000 之后的迁移使用 app/ 下的运行时模型：它们嵌入的 common.ModelTime
// 已是毫秒标记。AutoMigrate 只会建出可空 bigint，因此建表后显式收紧为
// NOT NULL DEFAULT 0，使 deleted_at = 0 能命中存活行。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700013000LeadTables)
}

// 由本迁移直接以毫秒标记建成的表。schema_coverage_test 据此确认它们已有迁移保证。
var createdWithMarkerTables = []string{"lead", "lead_follow_up"}

func _1786700013000LeadTables(db *gorm.DB, version string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if config.DatabaseConfig.Driver == "mysql" {
			tx = tx.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4")
		}
		if err := tx.Migrator().AutoMigrate(
			new(leadmodels.Lead),
			new(leadmodels.LeadFollowUp),
		); err != nil {
			return err
		}
		for _, table := range createdWithMarkerTables {
			if err := tx.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
				return err
			}
		}
		return tx.Create(&common.Migration{Version: version}).Error
	})
}
