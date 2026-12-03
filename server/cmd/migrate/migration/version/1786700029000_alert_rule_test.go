package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/alert/models"
	common "tianjixing/client-ops/common/models"
)

// openPreAlertRuleDB 建出迁移前的库形状：只有 sys_migration，没有 alert_rule。
func openPreAlertRuleDB(t *testing.T) *gorm.DB {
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

// 迁移必须建出 alert_rule、type 唯一索引，并写入简报钉死的四类规则；
// 唯一键用真实重复插入验证，避免仅有索引声明而数据库未生效。
func TestAlertRuleMigrationCreatesTableAndSeeds(t *testing.T) {
	db := openPreAlertRuleDB(t)

	if err := _1786700029000AlertRule(db, "alert-1786700029000", "alert"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !db.Migrator().HasTable(&models.AlertRule{}) {
		t.Fatal("alert_rule 未建出")
	}
	if !db.Migrator().HasIndex(&models.AlertRule{}, "uk_alert_rule_type") {
		t.Fatal("type 唯一索引未建")
	}

	var got []models.AlertRule
	if err := db.Order("id").Find(&got).Error; err != nil {
		t.Fatalf("读取种子: %v", err)
	}
	want := []struct {
		typeName  string
		days      string
		threshold int
	}{
		{typeName: "resource_expire", days: "[1,7,30]", threshold: 0},
		{typeName: "usage_threshold", days: "[0]", threshold: 1000},
		{typeName: "ak_expire", days: "[1,7,30]", threshold: 0},
		{typeName: "annual_fee_expire", days: "[1,7,30]", threshold: 0},
	}
	if len(got) != len(want) {
		t.Fatalf("种子行数 = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Type != want[i].typeName || got[i].Days != want[i].days ||
			got[i].UsageThreshold != want[i].threshold || got[i].Webhook != "" ||
			got[i].Status != models.RuleStatusEnabled {
			t.Errorf("种子 %d 不符简报: %+v", i, got[i])
		}
	}

	dup := models.AlertRule{Type: models.TypeResourceExpire, Days: "[1]", Status: models.RuleStatusEnabled}
	if err := db.Create(&dup).Error; err == nil {
		t.Fatal("type 唯一索引未生效：重复 resource_expire 插入成功")
	}
}

// 模拟版本行尚未写入时中断后的重跑：建表与种子均可重入，最终仍只有
// 四行规则、一条 alert 所属版本记录。
func TestAlertRuleMigrationIsRepeatable(t *testing.T) {
	db := openPreAlertRuleDB(t)

	if err := _1786700029000AlertRule(db, "alert-1786700029000", "alert"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := db.Where("version = ?", "alert-1786700029000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}
	if err := _1786700029000AlertRule(db, "alert-1786700029000", "alert"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var ruleCount int64
	if err := db.Model(&models.AlertRule{}).Count(&ruleCount).Error; err != nil {
		t.Fatal(err)
	}
	if ruleCount != 4 {
		t.Fatalf("重跑后规则数 = %d, want 4", ruleCount)
	}
	for _, typeName := range []string{
		models.TypeResourceExpire,
		models.TypeUsageThreshold,
		models.TypeAkExpire,
		models.TypeAnnualFeeExpire,
	} {
		var n int64
		if err := db.Model(&models.AlertRule{}).Where("type = ?", typeName).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("重跑后 type=%s 行数 = %d, want 1", typeName, n)
		}
	}

	var versionRow common.Migration
	if err := db.Where("version = ?", "alert-1786700029000").First(&versionRow).Error; err != nil {
		t.Fatalf("迁移未记录版本行: %v", err)
	}
	if versionRow.AppCode != "alert" {
		t.Errorf("app_code = %q, want alert", versionRow.AppCode)
	}
	var versionCount int64
	if err := db.Model(&common.Migration{}).Where("version = ?", "alert-1786700029000").Count(&versionCount).Error; err != nil {
		t.Fatal(err)
	}
	if versionCount != 1 {
		t.Fatalf("重跑后版本行 = %d, want 1", versionCount)
	}
}
