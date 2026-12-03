// Package aliyun 阿里云 Provider 实现（PRD F13）。
//
// SDK 选择与许可证（提交说明同步记录）：
//   - github.com/aliyun/alibaba-cloud-sdk-go v1.63.107（Apache-2.0）：
//     ECS DescribeRegions/DescribeInstances、域名 QueryDomainList、证书
//     ListUserCertificateOrder（cas 包，API 版本 2020-04-07）、账单
//     bssopenapi QueryInstanceBill。按 B 档红线口径作为「不修改、不分发、
//     保留版权声明」的编译依赖使用。
//   - github.com/aliyun/aliyun-oss-go-sdk v3.0.2（MIT）：OSS ListBuckets。
//     该 SDK 已是仓库直接依赖（common/file_store 在用），MIT 无附加条件。
//
// 接口取舍记录：
//   - 域名列表用 QueryDomainList 而非简报提的 DescribeDomains——后者是旧
//     HiChina 接口，alibaba-cloud-sdk-go 未收录；QueryDomainList 是
//     aliyundomain 服务的现行列表接口，字段等价（域名/实例 ID/到期时间）。
//   - ECS 资源分布各地域：先 DescribeRegions 动态枚举全量地域再逐个
//     DescribeInstances，避免固定常用地域列表漏掉新地域（每次同步多一次
//     调用，02:00 错峰无压力）。
//   - 域名/证书/BSS 为中心化服务，regionId 只参与签名不影响路由，统一用
//     cn-hangzhou 引导（SDK 端点表把所有地域映射到同一中心域名）。
//   - alibaba-cloud-sdk-go 为 V1 老式 SDK，不支持 ctx 传播；接口保留
//     ctx 参数，待未来迁移 V2 SDK 时接入，当前不使用。
package aliyun

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aliyun/alibaba-cloud-sdk-go/sdk/requests"
	"github.com/aliyun/alibaba-cloud-sdk-go/services/bssopenapi"
	"github.com/aliyun/alibaba-cloud-sdk-go/services/cas"
	"github.com/aliyun/alibaba-cloud-sdk-go/services/domain"
	"github.com/aliyun/alibaba-cloud-sdk-go/services/ecs"
	"github.com/aliyun/aliyun-oss-go-sdk/oss"

	log "github.com/go-admin-team/go-admin-core/v2/logger"

	"tianjixing/client-ops/app/cloud/provider"
)

// Aliyun 阿里云 Provider。无状态，可并发复用。
type Aliyun struct{}

// New 构造阿里云 Provider。
func New() *Aliyun { return &Aliyun{} }

// centralRegion 中心化服务（域名/证书/账单）与 ECS 地域枚举的引导地域。
const centralRegion = "cn-hangzhou"

// ossListEndpoint ListBuckets 的端点：任意地域端点都返回全账号 Bucket，
// 取官方示例常用的杭州端点；显式 https 前缀（该 SDK 缺省走 HTTP，而签名
// 请求里带凭据，必须加密传输）。
const ossListEndpoint = "https://oss-cn-hangzhou.aliyuncs.com"

// 分页大小（各接口官方上限内取较大值，减少请求轮数）与防御性页数上限。
const (
	ecsPageSize    = 100
	domainPageSize = 50
	certPageSize   = 50
	billPageSize   = 300
	ecsMaxPages    = 100 // 单地域实例数防御上限
	billMaxPages   = 20  // 单资源账单页扫描防御上限
)

// perpetualYear ECS 按量付费实例到期哨兵年份：阿里云以 2999-09-08T16:00Z
// 一类远未来值表示「无到期」，按年识别后落 NULL。
const perpetualYear = 2990

// ListResources 拉取该凭据下全部四类资源（F13 首版范围）。四类互相独立：
// 单类失败（如子账号缺 OSS 权限）只记 ERROR 日志跳过该类，不拖死其他类；
// 四类全失败才算本账号拉取失败。日志不含任何凭据内容。
func (a *Aliyun) ListResources(ctx context.Context, cred provider.Credential) ([]provider.Resource, error) {
	_ = ctx // V1 SDK 无 ctx 传播，保留参数供 V2 迁移
	collected := make([]provider.Resource, 0)
	var errs []string

	if res, err := listECS(cred); err != nil {
		log.Errorf("[CloudSync][aliyun] ECS 拉取失败：%v", err)
		errs = append(errs, "ECS: "+err.Error())
	} else {
		collected = append(collected, res...)
	}
	if res, err := listDomains(cred); err != nil {
		log.Errorf("[CloudSync][aliyun] 域名拉取失败：%v", err)
		errs = append(errs, "域名: "+err.Error())
	} else {
		collected = append(collected, res...)
	}
	if res, err := listCerts(cred); err != nil {
		log.Errorf("[CloudSync][aliyun] 证书拉取失败：%v", err)
		errs = append(errs, "证书: "+err.Error())
	} else {
		collected = append(collected, res...)
	}
	if res, err := listOSS(cred); err != nil {
		log.Errorf("[CloudSync][aliyun] OSS 拉取失败：%v", err)
		errs = append(errs, "OSS: "+err.Error())
	} else {
		collected = append(collected, res...)
	}

	if len(collected) == 0 && len(errs) > 0 {
		return nil, errors.New("阿里云全部资源类目拉取失败：" + strings.Join(errs, "; "))
	}
	return collected, nil
}

// GetBilling 查单个资源近一个已出账月的成本（BSS QueryInstanceBill）。
// 计划裁决：首版保守对接——产品码不在映射内、账单未出账、包年包月出账月
// 不在近月、权限缺失、接口报错，一律返回 0 不报错；成本口径待联调环境
// 验证后再校准。匹配多个计费项（配置变更拆条）时合计。
func (a *Aliyun) GetBilling(ctx context.Context, cred provider.Credential, r provider.Resource) (float64, error) {
	_ = ctx // V1 SDK 无 ctx 传播，保留参数供 V2 迁移
	code, ok := billingProductCode[r.Type]
	if !ok {
		return 0, nil
	}
	client, err := bssopenapi.NewClientWithAccessKey(centralRegion, cred.AccessKeyId, cred.AccessKeySecret)
	if err != nil {
		log.Errorf("[CloudSync][aliyun] 账单客户端构造失败，成本价置 0：%v", err)
		return 0, nil
	}
	cycle := lastSettledCycle(time.Now())
	var total float64
	for page := 1; page <= billMaxPages; page++ {
		req := bssopenapi.CreateQueryInstanceBillRequest()
		req.SetScheme("https")
		req.BillingCycle = cycle
		req.ProductCode = code
		req.PageSize = requests.NewInteger(billPageSize)
		req.PageNum = requests.NewInteger(page)
		resp, err := client.QueryInstanceBill(req)
		if err != nil {
			log.Errorf("[CloudSync][aliyun] 账单查询失败（账期 %s），成本价置 0：%v", cycle, err)
			return 0, nil
		}
		if !resp.Success {
			log.Errorf("[CloudSync][aliyun] 账单查询未成功（账期 %s，code=%s msg=%s），成本价置 0",
				cycle, resp.Code, resp.Message)
			return 0, nil
		}
		for _, item := range resp.Data.Items.Item {
			// 条目字段命名混用 InstanceID/InstanceId/ResourceInstanceId，任一
			// 命中即视为该实例的计费项。
			if item.InstanceID == r.InstanceId || item.InstanceId == r.InstanceId ||
				item.ResourceInstanceId == r.InstanceId {
				total += item.PretaxGrossAmount
			}
		}
		if len(resp.Data.Items.Item) < billPageSize {
			break // 末页
		}
	}
	return total, nil
}

// DeepLink 首版返回空串（计划裁决）：可配置控制台跳转由 R2-12 的
// cloud/service.DeepLink(db, r) 提供，不经 Provider 接口。
func (a *Aliyun) DeepLink(r provider.Resource) string { return "" }

// billingProductCode 资源类型 → BSS 产品码。ecs 有官方文档背书；domain/
// ssl/oss 的码值未经联调核实，查不到即返回 0（GetBilling 口径），联调时校准。
var billingProductCode = map[string]string{
	provider.TypeECS:    "ecs",
	provider.TypeDomain: "domain",
	provider.TypeCert:   "ssl",
	provider.TypeOSS:    "oss",
}

// lastSettledCycle 最近一个已出账月，格式 "2006-01"（当月账单未出，查上月；
// 跨年回退上一年 12 月）。
func lastSettledCycle(now time.Time) string {
	y, m, _ := now.Date()
	if m == time.January {
		y--
		m = time.December
	} else {
		m--
	}
	return fmt.Sprintf("%04d-%02d", y, int(m))
}

// listECS 逐地域枚举 ECS 实例：DescribeRegions 先取全量地域，再逐地域分页
// DescribeInstances。单地域失败只跳过该地域（记入 errs 供上层汇总），凭据
// 级错误（客户端构造）直接失败。
func listECS(cred provider.Credential) ([]provider.Resource, error) {
	regionClient, err := ecs.NewClientWithAccessKey(centralRegion, cred.AccessKeyId, cred.AccessKeySecret)
	if err != nil {
		return nil, err
	}
	regionsReq := ecs.CreateDescribeRegionsRequest()
	regionsReq.SetScheme("https")
	regionsResp, err := regionClient.DescribeRegions(regionsReq)
	if err != nil {
		return nil, err
	}
	var out []provider.Resource
	var errs []string
	for _, region := range regionsResp.Regions.Region {
		client, err := ecs.NewClientWithAccessKey(region.RegionId, cred.AccessKeyId, cred.AccessKeySecret)
		if err != nil {
			errs = append(errs, region.RegionId+": "+err.Error())
			continue
		}
		for page := 1; page <= ecsMaxPages; page++ {
			req := ecs.CreateDescribeInstancesRequest()
			req.SetScheme("https")
			req.RegionId = region.RegionId
			req.PageSize = requests.NewInteger(ecsPageSize)
			req.PageNumber = requests.NewInteger(page)
			resp, err := client.DescribeInstances(req)
			if err != nil {
				errs = append(errs, region.RegionId+": "+err.Error())
				break // 该地域放弃，继续其他地域
			}
			for _, inst := range resp.Instances.Instance {
				out = append(out, provider.Resource{
					Provider:   provider.ProviderAliyun,
					Type:       provider.TypeECS,
					InstanceId: inst.InstanceId,
					Name:       inst.InstanceName,
					Region:     inst.RegionId,
					Spec:       inst.InstanceType,
					ExpireAt:   parseEcsExpire(inst.ExpiredTime),
				})
			}
			if len(resp.Instances.Instance) < ecsPageSize {
				break // 末页
			}
		}
	}
	if len(errs) > 0 && len(out) > 0 {
		// 部分成功也必须留痕（审查 I1）：返回值无法区分「该地域无实例」
		// 与「该地域拉取失败」，28/30 地域成功时缺的两个地域当晚只有这行
		// 日志知道——与类目级失败处理的口径一致，只是不上抛中断。
		log.Errorf("[CloudSync][aliyun] ECS 部分地域拉取失败（已收录 %d 个实例，失败地域资源将缺失）：%s",
			len(out), strings.Join(errs, "; "))
	}
	if len(out) == 0 && len(errs) > 0 {
		return nil, errors.New("ECS 全部地域拉取失败：" + strings.Join(errs, "; "))
	}
	return out, nil
}

// listDomains 分页拉取账号下域名（aliyundomain 服务）。域名为全局资源、
// 无地域概念；实例 ID 缺失时回退用域名本身做唯一键。
func listDomains(cred provider.Credential) ([]provider.Resource, error) {
	client, err := domain.NewClientWithAccessKey(centralRegion, cred.AccessKeyId, cred.AccessKeySecret)
	if err != nil {
		return nil, err
	}
	var out []provider.Resource
	for page := 1; ; page++ {
		req := domain.CreateQueryDomainListRequest()
		req.SetScheme("https")
		req.PageSize = requests.NewInteger(domainPageSize)
		req.PageNum = requests.NewInteger(page)
		resp, err := client.QueryDomainList(req)
		if err != nil {
			return nil, err
		}
		for _, d := range resp.Data.Domain {
			instanceId := d.InstanceId
			if instanceId == "" {
				instanceId = d.DomainName
			}
			out = append(out, provider.Resource{
				Provider:   provider.ProviderAliyun,
				Type:       provider.TypeDomain,
				InstanceId: instanceId,
				Name:       d.DomainName,
				ExpireAt:   unixFlexible(d.ExpirationDateLong),
			})
		}
		if len(resp.Data.Domain) < domainPageSize {
			return out, nil // 末页
		}
	}
}

// listCerts 分页拉取账号下 SSL 证书订单（cas 包，API 版本 2020-04-07）。
// 证书中心为全局服务；证书名缺失时回退通用名称。
func listCerts(cred provider.Credential) ([]provider.Resource, error) {
	client, err := cas.NewClientWithAccessKey(centralRegion, cred.AccessKeyId, cred.AccessKeySecret)
	if err != nil {
		return nil, err
	}
	var out []provider.Resource
	for page := 1; ; page++ {
		req := cas.CreateListUserCertificateOrderRequest()
		req.SetScheme("https")
		req.ShowSize = requests.NewInteger(certPageSize)
		req.CurrentPage = requests.NewInteger(page)
		resp, err := client.ListUserCertificateOrder(req)
		if err != nil {
			return nil, err
		}
		for _, c := range resp.CertificateOrderList {
			name := c.Name
			if name == "" {
				name = c.CommonName
			}
			out = append(out, provider.Resource{
				Provider:   provider.ProviderAliyun,
				Type:       provider.TypeCert,
				InstanceId: c.InstanceId,
				Name:       name,
				Spec:       c.ProductName,
				ExpireAt:   unixFlexible(c.CertEndTime),
			})
		}
		if len(resp.CertificateOrderList) < certPageSize {
			return out, nil // 末页
		}
	}
}

// listOSS 分页拉取账号下 OSS Bucket。OSS 无到期时间字段（按量付费），
// ExpireAt 落 NULL；存储类型作规格。
func listOSS(cred provider.Credential) ([]provider.Resource, error) {
	client, err := oss.New(ossListEndpoint, cred.AccessKeyId, cred.AccessKeySecret)
	if err != nil {
		return nil, err
	}
	var out []provider.Resource
	var marker string
	for {
		opts := []oss.Option{oss.MaxKeys(1000)}
		if marker != "" {
			opts = append(opts, oss.Marker(marker))
		}
		result, err := client.ListBuckets(opts...)
		if err != nil {
			return nil, err
		}
		for _, b := range result.Buckets {
			out = append(out, provider.Resource{
				Provider:   provider.ProviderAliyun,
				Type:       provider.TypeOSS,
				InstanceId: b.Name,
				Name:       b.Name,
				Region:     b.Region,
				Spec:       b.StorageClass,
			})
		}
		if !result.IsTruncated {
			return out, nil
		}
		marker = result.NextMarker
	}
}

// ecsExpireLayouts ECS ExpiredTime 的解析布局，按序尝试。官方文档
// （DescribeInstances 返回参数）明示格式为 ISO8601 无秒的
// "yyyy-MM-ddTHH:mmZ"（如 2017-12-10T04:04Z），主布局据此而设；RFC3339
//（带秒）作兜底，防文档与实现漂移。
var ecsExpireLayouts = []string{
	"2006-01-02T15:04Z", // 官方格式（无秒）
	time.RFC3339,         // 带秒兜底
}

// parseEcsExpire 解析 ECS ExpiredTime（官方格式 "2017-12-10T04:04Z"）。
// 按量付费无到期概念，阿里云以远未来（2999-09-08T16:00Z 一类）作哨兵，
// 按年份识别为「无到期」落 NULL。解析失败记 ERROR 日志后落 NULL——
// 不硬填错误时间，也不静默：到期日是 F13 采集、R3 提醒的核心数据，
// 格式漂移必须能从日志找到（审查 K1）。
func parseEcsExpire(s string) *time.Time {
	if s == "" {
		return nil
	}
	var (
		t   time.Time
		err error
	)
	for _, layout := range ecsExpireLayouts {
		t, err = time.Parse(layout, s)
		if err == nil {
			break
		}
	}
	if err != nil {
		log.Errorf("[CloudSync][aliyun] ECS ExpiredTime 解析失败，expire_at 置 NULL：%q", s)
		return nil
	}
	if t.Year() >= perpetualYear {
		return nil
	}
	return &t
}

// unixFlexible 解析阿里云各服务口径不一的秒/毫秒时间戳：按数量级识别
// （域名 ExpirationDateLong 为秒，证书 CertEndTime 为毫秒）。非正值落 NULL。
func unixFlexible(v int64) *time.Time {
	if v <= 0 {
		return nil
	}
	if v > 1e12 {
		v /= 1000
	}
	t := time.Unix(v, 0).UTC()
	return &t
}
