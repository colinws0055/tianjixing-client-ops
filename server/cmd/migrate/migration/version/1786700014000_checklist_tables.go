package version

import (
	"runtime"

	"gorm.io/gorm"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 建交付清单模板项与清单项两张表，并写入 PRD 附录 A 的三形态默认项。
//
// 迁移体在独立会话中执行：迁移框架传入的 db 句柄被同进程所有迁移共享，
// gorm v1.31.2 实测中，把 Set 的返回值赋回会话变量、或跨模型复用已链式
// 使用过的句柄，都会触发 Statement 残留 panic（reflect: Field index out of range）。
// Session(NewDB: true) 让会话句柄每次链式调用克隆 Statement，隔离残留；
// Set 表选项因此只作用于 AutoMigrate 单条链，不赋回变量。
//
// DDL（AutoMigrate / ALTER）在 MySQL 隐式提交，事务无法将其纳入回滚
// （1786700003000 同此先例），故本迁移不包事务、写成可重跑：种子带
// count==0 保护，版本记录最后写入。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), _1786700014000ChecklistTables)
}

// 由本迁移直接以毫秒标记建成的表。schema_coverage_test 据此确认它们已有迁移保证。
var checklistTables = []string{"checklist_template_item", "checklist_item"}

func _1786700014000ChecklistTables(db *gorm.DB, version string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	// 表选项只作用于建表这一条链：不把 Set 的结果赋回会话变量 s，否则它会残留到之后的步骤。
	migrator := s.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4").Migrator()
	if err := migrator.AutoMigrate(
		new(checklistmodels.ChecklistTemplateItem),
		new(checklistmodels.ChecklistItem),
	); err != nil {
		return err
	}
	// 表很小，直接执行；列已是目标定义时 MODIFY 无害。
	for _, table := range checklistTables {
		if err := s.Exec("ALTER TABLE `" + table + "` MODIFY deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
			return err
		}
	}
	var count int64
	if err := s.Model(&checklistmodels.ChecklistTemplateItem{}).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		// 先 copy 再交给 GORM：Create 会把自增主键回写到切片元素，
		// 直接用包级全局 DefaultTemplateSeeds 会污染运行时数据。
		seeds := append([]checklistmodels.ChecklistTemplateItem{}, checklistmodels.DefaultTemplateSeeds...)
		if err := s.Create(&seeds).Error; err != nil {
			return err
		}
	}
	return s.Create(&common.Migration{Version: version}).Error
}
