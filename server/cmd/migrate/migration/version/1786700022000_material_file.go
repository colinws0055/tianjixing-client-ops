package version

import (
	"runtime"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/upload/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建资料文件元数据表 material_file（PRD F10，R2-3）。
//
// 迁移体在独立会话中执行，原因与 1786700014000 相同：迁移框架传入的
// db 句柄被同进程所有迁移共享，跨模型复用已链式使用过的句柄会触发
// Statement 残留 panic；Session(NewDB: true) 让会话句柄每次链式调用
// 克隆 Statement。DDL 在 MySQL 隐式提交，不包事务，写成可重跑：建表
// 先探测后执行，版本记录最后写；表内无种子数据。
//
// 注册走 ForApp("upload")，版本行落 upload-1786700022000。
// AutoMigrate 只建出可空的毫秒标记列，MySQL 上再按 1786700014000
// 先例收紧为 NOT NULL DEFAULT 0，与其余业务表同形；该 DDL 是
// MySQL 方言（MODIFY），SQLite 走不到这一步，列本就是整型默认 0。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("upload").SetVersion(migration.GetFilename(fileName), _1786700022000MaterialFile)
}

// 由本迁移建成的表。schema_coverage_test 据此确认它已有迁移保证。
var materialFileTables = []string{"material_file"}

func _1786700022000MaterialFile(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	if !migrator.HasTable(&models.MaterialFile{}) {
		if err := migrator.AutoMigrate(new(models.MaterialFile)); err != nil {
			return err
		}
	}
	if s.Dialector.Name() == "mysql" {
		// 幂等：列已是目标定义时 MODIFY 无害，失败重试路径重跑不报错。
		for _, table := range materialFileTables {
			if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
				return err
			}
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
