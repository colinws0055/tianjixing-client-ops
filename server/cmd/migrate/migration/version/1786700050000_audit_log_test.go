package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/audit/models"
	common "tianjixing/client-ops/common/models"
)

func openPreAuditLogDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatalf("automigrate sys_migration: %v", err)
	}
	return db
}

// 审计迁移建表并写 audit 命名空间版本行；无 ControlBy 是模型契约的一部分。
func TestAuditLogMigrationCreatesTable(t *testing.T) {
	db := openPreAuditLogDB(t)
	if err := _1786700050000AuditLog(db, "audit-1786700050000", "audit"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !db.Migrator().HasTable(&models.AuditLog{}) {
		t.Fatal("audit_log 未建出")
	}
	for _, column := range []string{"id", "user_id", "event", "object_type", "object_id", "old_value", "new_value", "created_at", "updated_at", "deleted_at"} {
		if !db.Migrator().HasColumn(&models.AuditLog{}, column) {
			t.Errorf("audit_log 缺列 %s", column)
		}
	}
	if db.Migrator().HasColumn(&models.AuditLog{}, "create_by") || db.Migrator().HasColumn(&models.AuditLog{}, "update_by") {
		t.Error("audit_log 不应包含 ControlBy 列")
	}
	var versionRow common.Migration
	if err := db.Where("version = ?", "audit-1786700050000").First(&versionRow).Error; err != nil {
		t.Fatalf("迁移版本行: %v", err)
	}
	if versionRow.AppCode != "audit" {
		t.Errorf("app_code = %q, want audit", versionRow.AppCode)
	}
}

// 模拟版本行未写入的中断重跑：建表幂等，最终只有一条版本行。
func TestAuditLogMigrationIsRepeatable(t *testing.T) {
	db := openPreAuditLogDB(t)
	if err := _1786700050000AuditLog(db, "audit-1786700050000", "audit"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "audit-1786700050000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := _1786700050000AuditLog(db, "audit-1786700050000", "audit"); err != nil {
		t.Fatalf("re-run: %v", err)
	}
	var count int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "audit-1786700050000").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", count)
	}
}
