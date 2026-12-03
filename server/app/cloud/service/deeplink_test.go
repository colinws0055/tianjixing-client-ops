package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/app/cloud/provider"
)

// openDeeplinkDB 建内存库；withDictTable 决定是否建出 sys_dict_data。
// false 模拟字典表尚不存在的库形状——DeepLink 查询报错也须回落默认映射，
// 不得把整个列表拖垮。
func openDeeplinkDB(t *testing.T, withDictTable bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	if withDictTable {
		if err := db.AutoMigrate(&adminmodels.SysDictData{}); err != nil {
			t.Fatalf("automigrate sys_dict_data: %v", err)
		}
	}
	return db
}

// seedDictRow 落一行 cloud_deeplink 字典数据（label=资源类型，value=URL 模板）。
func seedDictRow(t *testing.T, db *gorm.DB, label, value string) {
	t.Helper()
	row := adminmodels.SysDictData{
		DictSort:  1,
		DictLabel: label,
		DictValue: value,
		DictType:  deeplinkDictType,
		Status:    1,
		IsDefault: "N",
		Default:   "N",
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

// builtinWant 内置默认映射的钉死取值（与迁移 1786700026000 种子一致，
// 简报逐字给定）。写字面量而非引用实现里的 map，否则测试是同义反复。
var builtinWant = map[string]string{
	"ecs":    "https://ecs.console.aliyun.com/?instanceId={instanceId}",
	"domain": "https://dc.console.aliyun.com/next/index#/domain-list/all?domainName={instanceId}",
	"cert":   "https://yundun.console.aliyun.com/?p=cas#/certify/cert-list",
	"oss":    "https://oss.console.aliyun.com/bucket/{instanceId}/overview",
}

// TestDeepLinkBuiltinDefaults 字典缺失（表在、无行）时四类资源回落内置
// 默认映射，{instanceId} 占位符替换为实例 ID；cert 模板无占位符，原样返回。
func TestDeepLinkBuiltinDefaults(t *testing.T) {
	db := openDeeplinkDB(t, true)
	cases := []struct {
		typ     string
		inst    string
		wantKey string // 期望值 = builtinWant[wantKey] 中 {instanceId} 替换为 inst
	}{
		{"ecs", "i-123abc", "ecs"},
		{"domain", "example.com", "domain"},
		{"cert", "cert-9x", "cert"},
		{"oss", "bucket-a", "oss"},
	}
	for _, tc := range cases {
		want := builtinWant[tc.wantKey]
		if tc.typ != "cert" {
			want = replaceInstanceID(want, tc.inst)
		}
		got := DeepLink(db, provider.Resource{Type: tc.typ, InstanceId: tc.inst})
		if got != want {
			t.Errorf("%s: DeepLink = %q, want %q", tc.typ, got, want)
		}
	}
}

// replaceInstanceID 测试侧独立实现占位符替换，不引用被测代码的替换逻辑。
func replaceInstanceID(tpl, inst string) string {
	out := make([]byte, 0, len(tpl))
	ph := "{instanceId}"
	for i := 0; i < len(tpl); {
		if i+len(ph) <= len(tpl) && tpl[i:i+len(ph)] == ph {
			out = append(out, inst...)
			i += len(ph)
			continue
		}
		out = append(out, tpl[i])
		i++
	}
	return string(out)
}

// TestDeepLinkFallsBackWhenDictTableMissing 字典表不存在（查询报错）时
// 回落内置默认映射，不报错、不返回空。
func TestDeepLinkFallsBackWhenDictTableMissing(t *testing.T) {
	db := openDeeplinkDB(t, false)
	got := DeepLink(db, provider.Resource{Type: provider.TypeECS, InstanceId: "i-1"})
	if got != "https://ecs.console.aliyun.com/?instanceId=i-1" {
		t.Fatalf("字典表缺失时 DeepLink = %q, want 内置默认", got)
	}
}

// TestDeepLinkDictOverrideWins 字典覆盖优先：改 dict 值后链接跟随变化；
// 未覆盖的类型仍走内置默认。
func TestDeepLinkDictOverrideWins(t *testing.T) {
	db := openDeeplinkDB(t, true)
	seedDictRow(t, db, "ecs", "https://custom.example.com/ecs/{instanceId}")
	r := provider.Resource{Type: provider.TypeECS, InstanceId: "i-9x"}
	if got := DeepLink(db, r); got != "https://custom.example.com/ecs/i-9x" {
		t.Fatalf("字典覆盖未生效：DeepLink = %q", got)
	}
	// 改 dict 值后链接跟随变化（F15「映射表可配置」的核心行为）。
	if err := db.Model(&adminmodels.SysDictData{}).
		Where("dict_type = ? AND dict_label = ?", deeplinkDictType, "ecs").
		Update("dict_value", "https://v2.example.com/{instanceId}").Error; err != nil {
		t.Fatal(err)
	}
	if got := DeepLink(db, r); got != "https://v2.example.com/i-9x" {
		t.Fatalf("改 dict 值后链接未跟随：DeepLink = %q", got)
	}
	// 未覆盖的类型仍走内置默认。
	if got := DeepLink(db, provider.Resource{Type: provider.TypeOSS, InstanceId: "bkt"}); got != "https://oss.console.aliyun.com/bucket/bkt/overview" {
		t.Fatalf("未覆盖类型应走内置默认，得到 %q", got)
	}
}

// TestDeepLinkDictCanMapTypeBeyondBuiltin 字典可给内置映射之外的类型
// 配模板（可配置映射不限于四类）。
func TestDeepLinkDictCanMapTypeBeyondBuiltin(t *testing.T) {
	db := openDeeplinkDB(t, true)
	seedDictRow(t, db, "rds", "https://rds.example.com/{instanceId}")
	got := DeepLink(db, provider.Resource{Type: "rds", InstanceId: "rm-1"})
	if got != "https://rds.example.com/rm-1" {
		t.Fatalf("字典扩展类型 DeepLink = %q", got)
	}
}

// TestDeepLinkEmptyDictValueFallsBack 字典值为空视为缺失，回落内置默认
//（不把空模板替换成残缺链接）。
func TestDeepLinkEmptyDictValueFallsBack(t *testing.T) {
	db := openDeeplinkDB(t, true)
	seedDictRow(t, db, "ecs", "")
	got := DeepLink(db, provider.Resource{Type: provider.TypeECS, InstanceId: "i-1"})
	if got != "https://ecs.console.aliyun.com/?instanceId=i-1" {
		t.Fatalf("空字典值应回落内置默认，得到 %q", got)
	}
}

// TestDeepLinkIgnoresSoftDeletedOverride 软删的字典行不参与映射
//（GORM softDelete 自动过滤），回落内置默认。
func TestDeepLinkIgnoresSoftDeletedOverride(t *testing.T) {
	db := openDeeplinkDB(t, true)
	seedDictRow(t, db, "ecs", "https://custom.example.com/{instanceId}")
	if err := db.Where("dict_type = ? AND dict_label = ?", deeplinkDictType, "ecs").
		Delete(&adminmodels.SysDictData{}).Error; err != nil {
		t.Fatal(err)
	}
	got := DeepLink(db, provider.Resource{Type: provider.TypeECS, InstanceId: "i-1"})
	if got != "https://ecs.console.aliyun.com/?instanceId=i-1" {
		t.Fatalf("软删字典行应被忽略，得到 %q", got)
	}
}

// TestDeepLinkUnknownTypeReturnsEmptyString 未知类型（字典无行、内置默认
// 也没有）返回空串，前端据此不渲染跳转按钮。
func TestDeepLinkUnknownTypeReturnsEmptyString(t *testing.T) {
	db := openDeeplinkDB(t, true)
	if got := DeepLink(db, provider.Resource{Type: "unknown", InstanceId: "x"}); got != "" {
		t.Fatalf("未知类型 DeepLink = %q, want 空串", got)
	}
}
