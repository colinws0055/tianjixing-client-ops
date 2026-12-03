// Package provider 云资源 Provider 抽象（PRD §7/F13）：多云以接口适配，
// 阿里云为首个实现。接口三方法与取值是简报钉死的契约，改动须经计划裁决。
package provider

import (
	"context"
	"time"
)

// 资源类型常量（cloud_resource.type 的取值域）。
const (
	TypeECS    = "ecs"
	TypeDomain = "domain"
	TypeCert   = "cert"
	TypeOSS    = "oss"
)

// 云厂商常量（cloud_resource.provider / cloud_account.provider 的取值域）。
const ProviderAliyun = "aliyun"

// Credential 解密后的云账号凭据。明文只在同步调用栈内存在（解密 → 传给
// Provider → 返回后即弃），不得落日志、不得落库（PRD §5）。
type Credential struct {
	AccessKeyId     string
	AccessKeySecret string
}

// Resource 云资源的 Provider 无关表示。Provider/Type 由实现方填常量；
// ExpireAt 为 nil 表示无到期概念（如按量付费 OSS Bucket）。
type Resource struct {
	Provider   string
	Type       string
	InstanceId string
	Name       string
	Region     string
	Spec       string
	ExpireAt   *time.Time
	CostPrice  float64
}

// CloudProvider 多云适配器接口（PRD §7 原文三方法）：
//
//   - ListResources：列出该凭据可见的全部资源（ECS/域名/证书/OSS 等）。
//   - GetBilling：查单个资源指定账期的成本价；不可得时返回 0 不报错
//     （计划裁决：首版 BSS 实例账单查询保守实现，联调环境再校准）。
//   - DeepLink：控制台跳转链接；首版返回空串——可配置映射由 R2-12 的
//     cloud/service.DeepLink(db, r) 提供，不经本接口。
type CloudProvider interface {
	ListResources(ctx context.Context, cred Credential) ([]Resource, error)
	GetBilling(ctx context.Context, cred Credential, r Resource) (float64, error)
	DeepLink(r Resource) string
}
