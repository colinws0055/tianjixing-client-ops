package version

import (
	"runtime"

	"gorm.io/gorm"

	projectmodels "tianjixing/client-ops/app/project/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建代码仓库登记表，并把 deleted_at 收紧为 NOT NULL 毫秒标记。
//
// 迁移体在独立会话中执行，原因与 1786700014000 相同：共享句柄跨模型复用会 Statement 残留 panic，
// Set 表选项只作用于 AutoMigrate 单条链，不赋回变量。
//
// DDL 在 MySQL 隐式提交，故本迁移不包事务、写成可重跑：本表无种子，版本记录最后写入。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700016000RepoInfoTable)
}

// 由本迁移直接以毫秒标记建成的表。schema_coverage_test 据此确认它已有迁移保证。
var repoInfoTables = []string{"repo_info"}

func _1786700016000RepoInfoTable(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	// 表选项只作用于建表这一条链：不把 Set 的结果赋回会话变量 s，否则它会残留到之后的步骤。
	migrator := s.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4").Migrator()
	if err := migrator.AutoMigrate(new(projectmodels.RepoInfo)); err != nil {
		return err
	}
	for _, table := range repoInfoTables {
		if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
			return err
		}
	}
	return s.Create(&common.Migration{Version: version}).Error
}
