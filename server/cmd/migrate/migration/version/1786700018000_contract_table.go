package version

import (
	"runtime"

	"gorm.io/gorm"

	contractmodels "tianjixing/client-ops/app/contract/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建合同表。金额与年服务费为 decimal(12,2)；年费到期日入库并建索引，供 R3 提醒扫描。
//
// 迁移体在独立会话中执行，原因与 1786700014000 相同：Set 表选项只作用于 AutoMigrate 单条链，不赋回变量。
//
// DDL 在 MySQL 隐式提交，故本迁移不包事务、写成可重跑：版本记录最后写入。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700018000ContractTable)
}

// 由本迁移直接以毫秒标记建成的表。schema_coverage_test 据此确认它已有迁移保证。
var contractTables = []string{"contract"}

func _1786700018000ContractTable(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	// 表选项只作用于建表这一条链：不把 Set 的结果赋回会话变量 s，否则它会残留到之后的步骤。
	migrator := s.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4").Migrator()
	if err := migrator.AutoMigrate(new(contractmodels.Contract)); err != nil {
		return err
	}
	// 表很小，直接执行；列已是目标定义时 MODIFY 无害。
	for _, table := range contractTables {
		if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
			return err
		}
	}
	return s.Create(&common.Migration{Version: version}).Error
}
