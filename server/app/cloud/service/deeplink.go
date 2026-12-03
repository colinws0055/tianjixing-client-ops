// 云资源一键跳转（PRD F15）：资源类型 → 云厂商控制台 URL 模板，模板经
// sys_dict 可配置（后台字典页面天然可编辑），内置默认映射作回落。
package service

import (
	"strings"

	"gorm.io/gorm"

	adminmodels "tianjixing/client-ops/app/admin/models"
	"tianjixing/client-ops/app/cloud/provider"
)

// deeplinkDictType sys_dict 中深链映射的字典类型（迁移 1786700026000 种子）。
// dict_label 为资源类型（ecs/domain/cert/oss），dict_value 为 URL 模板。
const deeplinkDictType = "cloud_deeplink"

// instanceIdPlaceholder 模板中唯一占位符（计划裁决）：四类资源的实例 ID /
// 域名 / bucket 名都进这一个位。
const instanceIdPlaceholder = "{instanceId}"

// defaultDeepLinks 内置默认映射（fallback）：字典缺失/条目为空时回落，
// 类型连这里也没有则空串。值与迁移 1786700026000 的种子一致，改动须两处
// 同步（两侧测试各自钉死取值）。
var defaultDeepLinks = map[string]string{
	provider.TypeECS:    "https://ecs.console.aliyun.com/?instanceId={instanceId}",
	provider.TypeDomain: "https://dc.console.aliyun.com/next/index#/domain-list/all?domainName={instanceId}",
	provider.TypeCert:   "https://yundun.console.aliyun.com/?p=cas#/certify/cert-list",
	provider.TypeOSS:    "https://oss.console.aliyun.com/bucket/{instanceId}/overview",
}

// DeepLink 返回资源 r 的控制台跳转链接。优先读 sys_dict
// （dict_type=cloud_deeplink，dict_label=资源类型）取 URL 模板并替换
// {instanceId}；字典条目缺失/值为空/查询失败（含字典表不存在）一律回落
// 内置默认映射，仍无则返回空串（前端据此不渲染跳转入口）。
//
// 查询错误不上抛：deepLink 是便利字段，绝不能拖垮整个资源列表；字典行
// 的软删由 GORM softDelete 自动过滤（删掉的覆盖条目视为缺失）。
func DeepLink(db *gorm.DB, r provider.Resource) string {
	tpl := dictDeepLinkTemplate(db, r.Type)
	if tpl == "" {
		tpl = defaultDeepLinks[r.Type]
	}
	if tpl == "" {
		return ""
	}
	return strings.ReplaceAll(tpl, instanceIdPlaceholder, r.InstanceId)
}

// dictDeepLinkTemplate 查字典模板；缺失/软删/值为空/查询失败（含表不存在、
// db 为 nil）一律返回空串，由调用方回落默认映射。
func dictDeepLinkTemplate(db *gorm.DB, resType string) string {
	if db == nil {
		return ""
	}
	var row adminmodels.SysDictData
	err := db.Where("dict_type = ? AND dict_label = ?", deeplinkDictType, resType).
		First(&row).Error
	if err != nil || row.DictValue == "" {
		return ""
	}
	return row.DictValue
}
