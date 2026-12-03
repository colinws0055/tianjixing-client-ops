package version

import (
	"runtime"

	"gorm.io/gorm"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 为 checklist_item 加收集状态三态列（未收集/已收集/已确认，F9）并建索引。
//
// 迁移体在独立会话中执行（原因与 1786700014000 相同：迁移框架传入的 db
// 句柄被同进程所有迁移共享，跨模型复用已链式使用过的句柄会触发 Statement
// 残留 panic；Session(NewDB: true) 让会话句柄每次链式调用克隆 Statement）。
// DDL 在 MySQL 隐式提交，不包事务，写成可重跑：列与索引都先探测后执行，
// 版本记录最后写。
//
// 注册走 ForApp("checklist")（按简报规定）。注意同模块先例 1786700014000
// 实际走的是框架式 Migrate.SetVersion（sys_migration 记为 app_code 为空的
// 核心迁移）；本迁移是 checklist 模块第一个按应用注册的迁移，版本行落
// checklist-1786700021000。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("checklist").SetVersion(migration.GetFilename(fileName), _1786700021000ChecklistStatus)
}

func _1786700021000ChecklistStatus(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	migrator := s.Migrator()
	// AddColumn 按模型 tag 生成 ALTER TABLE checklist_item ADD COLUMN
	// status varchar(16) NOT NULL DEFAULT '未收集'：MySQL 与 SQLite 都会
	// 把存量行回填为默认值「未收集」。
	if !migrator.HasColumn(&checklistmodels.ChecklistItem{}, "status") {
		if err := migrator.AddColumn(&checklistmodels.ChecklistItem{}, "status"); err != nil {
			return err
		}
	}
	if !migrator.HasIndex(&checklistmodels.ChecklistItem{}, "Status") {
		if err := migrator.CreateIndex(&checklistmodels.ChecklistItem{}, "Status"); err != nil {
			return err
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
