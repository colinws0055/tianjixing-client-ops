package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "tianjixing/client-ops/app/admin/models"
	common "tianjixing/client-ops/common/models"
)

// openPreDeeplinkDictDB 建出迁移前的库形状：sys_migration 与两张字典表
//（框架迁移早已建好）已存在，没有 cloud_deeplink 种子。
func openPreDeeplinkDictDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&common.Migration{}, &adminmodels.SysDictType{}, &adminmodels.SysDictData{}); err != nil {
		t.Fatalf("automigrate sys_migration/sys_dict_type/sys_dict_data: %v", err)
	}
	return db
}

// deeplinkSeedWant 种子取值钉死（简报逐字给定；与 app/cloud/service 的
// 内置 fallback 映射一致，两侧测试各自钉住取值，改动须两处同步）。
var deeplinkSeedWant = map[string]string{
	"ecs":    "https://ecs.console.aliyun.com/?instanceId={instanceId}",
	"domain": "https://dc.console.aliyun.com/next/index#/domain-list/all?domainName={instanceId}",
	"cert":   "https://yundun.console.aliyun.com/?p=cas#/certify/cert-list",
	"oss":    "https://oss.console.aliyun.com/bucket/{instanceId}/overview",
}

// 迁移写入字典类型行与四条数据行，值与简报钉死的一致。
func TestCloudDeeplinkDictMigrationSeedsFourTemplates(t *testing.T) {
	db := openPreDeeplinkDictDB(t)

	if err := _1786700026000CloudDeeplinkDict(db, "cloud-1786700026000", "cloud"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var dt adminmodels.SysDictType
	if err := db.Where("dict_type = ?", "cloud_deeplink").First(&dt).Error; err != nil {
		t.Fatalf("字典类型行未插入：%v", err)
	}
	if dt.DictName == "" || dt.Status != 1 {
		t.Fatalf("字典类型行字段不符：name=%q status=%d", dt.DictName, dt.Status)
	}

	var n int64
	if err := db.Model(&adminmodels.SysDictData{}).Where("dict_type = ?", "cloud_deeplink").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("cloud_deeplink 数据行 = %d, want 4", n)
	}
	for label, value := range deeplinkSeedWant {
		var row adminmodels.SysDictData
		if err := db.Where("dict_type = ? AND dict_label = ?", "cloud_deeplink", label).First(&row).Error; err != nil {
			t.Fatalf("缺少 %s 的数据行：%v", label, err)
		}
		if row.DictValue != value {
			t.Fatalf("%s 模板 = %q, want %q", label, row.DictValue, value)
		}
		if row.Status != 1 {
			t.Fatalf("%s 数据行 status = %d, want 1", label, row.Status)
		}
	}
}

// 迁移记录自己的版本行，app_code 取注册时归属的 cloud。
func TestCloudDeeplinkDictMigrationRecordsItsVersion(t *testing.T) {
	db := openPreDeeplinkDictDB(t)

	if err := _1786700026000CloudDeeplinkDict(db, "cloud-1786700026000", "cloud"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var got common.Migration
	if err := db.Where("version = ?", "cloud-1786700026000").First(&got).Error; err != nil {
		t.Fatalf("迁移未记录版本行（下次启动会重复执行）：%v", err)
	}
	if got.AppCode != "cloud" {
		t.Errorf("app_code = %q, want cloud", got.AppCode)
	}
}

// 迁移体可重跑且不覆盖管理员修改：删版本行重跑，种子仍各只有一行；
// 重跑前在字典页改过的模板值保持不变；中途缺失的单行（模拟类型行写入后、
// 数据行写入前崩溃）重跑能补齐。
func TestCloudDeeplinkDictMigrationIsRepeatable(t *testing.T) {
	db := openPreDeeplinkDictDB(t)

	if err := _1786700026000CloudDeeplinkDict(db, "cloud-1786700026000", "cloud"); err != nil {
		t.Fatalf("first run: %v", err)
	}

	// 模拟管理员在字典页改了 ecs 的模板。
	if err := db.Model(&adminmodels.SysDictData{}).
		Where("dict_type = ? AND dict_label = ?", "cloud_deeplink", "ecs").
		Update("dict_value", "https://admin-edited.example.com/{instanceId}").Error; err != nil {
		t.Fatal(err)
	}
	// 模拟中途崩溃：cert 行丢失、版本行未留。
	if err := db.Where("dict_type = ? AND dict_label = ?", "cloud_deeplink", "cert").
		Delete(&adminmodels.SysDictData{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("version = ?", "cloud-1786700026000").Delete(&common.Migration{}).Error; err != nil {
		t.Fatalf("remove version row: %v", err)
	}

	if err := _1786700026000CloudDeeplinkDict(db, "cloud-1786700026000", "cloud"); err != nil {
		t.Fatalf("re-run: %v", err)
	}

	var n int64
	if err := db.Model(&adminmodels.SysDictData{}).Where("dict_type = ?", "cloud_deeplink").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("重跑后数据行 = %d, want 4（种子必须幂等）", n)
	}
	var typeN int64
	if err := db.Model(&adminmodels.SysDictType{}).Where("dict_type = ?", "cloud_deeplink").Count(&typeN).Error; err != nil {
		t.Fatal(err)
	}
	if typeN != 1 {
		t.Fatalf("重跑后类型行 = %d, want 1", typeN)
	}
	// 管理员改过的值不被重跑覆盖。
	var ecsRow adminmodels.SysDictData
	if err := db.Where("dict_type = ? AND dict_label = ?", "cloud_deeplink", "ecs").First(&ecsRow).Error; err != nil {
		t.Fatal(err)
	}
	if ecsRow.DictValue != "https://admin-edited.example.com/{instanceId}" {
		t.Fatalf("重跑覆盖了管理员修改：ecs = %q", ecsRow.DictValue)
	}
	// 崩溃时丢失的 cert 行被补齐为种子值。
	var certRow adminmodels.SysDictData
	if err := db.Where("dict_type = ? AND dict_label = ?", "cloud_deeplink", "cert").First(&certRow).Error; err != nil {
		t.Fatal(err)
	}
	if certRow.DictValue != deeplinkSeedWant["cert"] {
		t.Fatalf("重跑未补齐缺失行：cert = %q", certRow.DictValue)
	}
}
