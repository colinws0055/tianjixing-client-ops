package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/ticket/models"
	common "tianjixing/client-ops/common/models"
)

func openPreTicketDB(t *testing.T) *gorm.DB {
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

func TestTicketMigrationCreatesTablesAndIndexes(t *testing.T) {
	db := openPreTicketDB(t)
	if err := _1786700040000Ticket(db, "ticket-1786700040000", "ticket"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, table := range []any{&models.Ticket{}, &models.TicketComment{}} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("%T 对应表未建出", table)
		}
	}
	for _, column := range []string{"customer_id", "project_id", "title", "content", "channel", "status", "assignee"} {
		if !db.Migrator().HasColumn(&models.Ticket{}, column) {
			t.Errorf("ticket 缺列 %s", column)
		}
	}
	for _, column := range []string{"ticket_id", "author_type", "author_id", "content"} {
		if !db.Migrator().HasColumn(&models.TicketComment{}, column) {
			t.Errorf("ticket_comment 缺列 %s", column)
		}
	}
	if !db.Migrator().HasIndex(&models.Ticket{}, "idx_ticket_customer_id") {
		t.Error("ticket.customer_id 索引未建")
	}
	if !db.Migrator().HasIndex(&models.TicketComment{}, "idx_ticket_comment_ticket_id") {
		t.Error("ticket_comment.ticket_id 索引未建")
	}
	var versionRow common.Migration
	if err := db.Where("version = ?", "ticket-1786700040000").First(&versionRow).Error; err != nil {
		t.Fatalf("迁移版本行未写入：%v", err)
	}
	if versionRow.AppCode != "ticket" {
		t.Fatalf("app_code=%q, want ticket", versionRow.AppCode)
	}
}

// 模拟版本行写入前中断后的重跑：两表 DDL 可重入，最终只留一条版本行。
func TestTicketMigrationIsRepeatable(t *testing.T) {
	db := openPreTicketDB(t)
	if err := _1786700040000Ticket(db, "ticket-1786700040000", "ticket"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "ticket-1786700040000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := _1786700040000Ticket(db, "ticket-1786700040000", "ticket"); err != nil {
		t.Fatalf("re-run: %v", err)
	}
	var count int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "ticket-1786700040000").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("重跑后版本行=%d, want 1", count)
	}
}
