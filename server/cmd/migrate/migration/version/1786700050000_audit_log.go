package version

import (
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/audit/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建敏感操作审计表 audit_log（PRD F20）。DDL 可重跑；MySQL 的软删标记
// 与其他业务表统一为 NOT NULL DEFAULT 0，版本行归 audit 命名空间。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("audit").SetVersion(migration.GetFilename(fileName), _1786700050000AuditLog)
}

// schema_coverage_test 据此确认 runtime ModelTime 已有方言转换保证。
var auditLogTables = []string{"audit_log"}

func _1786700050000AuditLog(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	if !migrator.HasTable(&models.AuditLog{}) {
		if err := migrator.AutoMigrate(new(models.AuditLog)); err != nil {
			return err
		}
	}
	if s.Dialector.Name() == "mysql" {
		for _, table := range auditLogTables {
			if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
				return err
			}
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
