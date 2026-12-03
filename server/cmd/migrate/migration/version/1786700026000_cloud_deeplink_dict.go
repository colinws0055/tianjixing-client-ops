package version

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/cmd/migrate/migration"
	common "tianjixing/client-ops/common/models"
)

// 写入云资源控制台跳转的字典种子（PRD F15「映射表可配置」）：
// sys_dict_type 一行 cloud_deeplink + sys_dict_data 四行
// （ecs/domain/cert/oss → 阿里云控制台 URL 模板）。只写数据不建表
// （两张字典表由框架迁移早已建好）。
//
// 迁移体在独立会话中执行，原因与 1786700017000 相同。不包事务、写成可重跑：
// 字典类型行与四条数据行各自按自然键查重，存在即跳过、缺失才补——不更新
// 已有行，管理员在字典页面改过的模板不得被重跑覆盖；逐行而非整段跳过，
// 类型行写入后、数据行写入前崩溃的重跑仍能补齐缺失行。版本记录最后写。
//
// 注册走 ForApp("cloud")，版本行落 cloud-1786700026000。
// 种子值与 app/cloud/service 的内置 fallback 映射一致（改动须两处同步，
// 两侧测试各自钉死取值）。
func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("cloud").SetVersion(migration.GetFilename(fileName), _1786700026000CloudDeeplinkDict)
}

// cloudDeeplinkDictType 字典类型名，与 app/cloud/service 的 deeplinkDictType
// 是同一约定（service 侧不导出，此处独立声明）。
const cloudDeeplinkDictType = "cloud_deeplink"

// cloudDeeplinkSeeds 四类资源的默认 URL 模板。{instanceId} 是唯一占位符
// （实例 ID/域名/bucket 名都进这个位）；cert 为列表页链接，无占位符。
var cloudDeeplinkSeeds = []adminmodels.SysDictData{
	{DictSort: 1, DictLabel: "ecs", DictType: cloudDeeplinkDictType, Status: 1, IsDefault: "N", Default: "N",
		DictValue: "https://ecs.console.aliyun.com/?instanceId={instanceId}"},
	{DictSort: 2, DictLabel: "domain", DictType: cloudDeeplinkDictType, Status: 1, IsDefault: "N", Default: "N",
		DictValue: "https://dc.console.aliyun.com/next/index#/domain-list/all?domainName={instanceId}"},
	{DictSort: 3, DictLabel: "cert", DictType: cloudDeeplinkDictType, Status: 1, IsDefault: "N", Default: "N",
		DictValue: "https://yundun.console.aliyun.com/?p=cas#/certify/cert-list"},
	{DictSort: 4, DictLabel: "oss", DictType: cloudDeeplinkDictType, Status: 1, IsDefault: "N", Default: "N",
		DictValue: "https://oss.console.aliyun.com/bucket/{instanceId}/overview"},
}

func _1786700026000CloudDeeplinkDict(db *gorm.DB, version, appCode string) error {
	s := db.Session(&gorm.Session{NewDB: true})
	// 字典类型行（幂等）：按 dict_type 查重，存在即跳过。
	var typeCount int64
	if err := s.Model(&adminmodels.SysDictType{}).
		Where("dict_type = ?", cloudDeeplinkDictType).Count(&typeCount).Error; err != nil {
		return err
	}
	if typeCount == 0 {
		dictType := adminmodels.SysDictType{
			DictName: "云资源控制台跳转",
			DictType: cloudDeeplinkDictType,
			Status:   1,
			Remark:   "云资源类型 → 云厂商控制台 URL 模板，云资源列表一键跳转使用",
		}
		if err := s.Create(&dictType).Error; err != nil {
			return err
		}
	}
	// 四条数据行（幂等）：逐条按 (dict_type, dict_label) 查重，缺失才补，
	// 不更新已有行（保护字典页的管理员修改）。
	for i := range cloudDeeplinkSeeds {
		seed := cloudDeeplinkSeeds[i]
		var n int64
		if err := s.Model(&adminmodels.SysDictData{}).
			Where("dict_type = ? AND dict_label = ?", cloudDeeplinkDictType, seed.DictLabel).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			if err := s.Create(&seed).Error; err != nil {
				return err
			}
		}
	}
	return s.Create(&common.Migration{Version: version, AppCode: appCode}).Error
}
