package version

import (
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/ticket/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建简单工单与时间线表（F19）。注册到 ticket 应用命名空间，DDL 可重跑。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("ticket").SetVersion(migration.GetFilename(fileName), _1786700040000Ticket)
}

var ticketTables = []string{"ticket", "ticket_comment"}

func _1786700040000Ticket(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	for _, table := range []any{new(models.Ticket), new(models.TicketComment)} {
		if !migrator.HasTable(table) {
			if err := migrator.AutoMigrate(table); err != nil {
				return err
			}
		}
	}
	if s.Dialector.Name() == "mysql" {
		for _, table := range ticketTables {
			if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
				return err
			}
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
