package config

import (
	"fmt"
	"strings"
)

var ExtConfig Extend

// Extend 扩展配置
//
//	extend:
//	  demo:
//	    name: demo-name
//
// 使用方法： config.ExtConfig......即可！！
type Extend struct {
	AMap           AMap // 这里配置对应配置文件的结构即可
	FileStore      FileStore
	RateLimit      RateLimit
	Shutdown       Shutdown
	JwtClient      JwtClient `json:"jwt-client"`
	Upload         Upload
	Wechat         Wechat
	TrustedProxies TrustedProxies `json:"trustedProxies"`
}

// JwtClient 微信小程序端 JWT 配置，与内部 jwt 段物理分离：两把签名密钥，
// 内部签发的 token 在 /api/client 路由组一律被拒（见 app/client/client_jwt_test.go）。
//
//	extend:
//	  jwt-client:
//	    signingKey: ...
//	    timeout: 3600
//
// 该段由 core 的 extend 解码器分发：YAML 先转 JSON 再按 json tag 解码，
// 键名 jwt-client 带连字符、无法靠字段名大小写不敏感匹配兜底，必须写 tag。
type JwtClient struct {
	// SigningKey 客户端 token 签名密钥，必须与内部 jwt.secret 取不同的值。
	SigningKey string
	// Timeout token 有效期，单位秒；0 或缺省时由使用方取自己的默认值。
	Timeout int64
}

// DefaultUploadPath 是 extend.upload.path 未配置时的落盘根目录。
const DefaultUploadPath = "./uploads"

// Upload 资料文件本地磁盘存储（R2-3，PRD F10/§7）。
//
//	extend:
//	  upload:
//	    path: ./uploads
//
// 资料文件走本地磁盘而非对象存储（common/file_store 是另一条链路，
// 与本段无关）：单机部署下内部盘 + 备份即可。段名与字段名均为
// 小写单词，键名不带连字符，解码时无需 json tag（对照 jwt-client
// 的例外）。Path 相对进程工作目录。
type Upload struct {
	// Path 落盘根目录；缺省取 DefaultUploadPath。
	Path string
}

// Root 返回落盘根目录，未配置时用默认值。
func (u Upload) Root() string {
	if u.Path == "" {
		return DefaultUploadPath
	}
	return u.Path
}

// Wechat 微信小程序登录凭据（R2-6，PRD F11 登录）。
//
//	extend:
//	  wechat:
//	    appid: ...
//	    secret: ...
//	    baseUrl: https://api.weixin.qq.com
//
// 段名与字段名均为小写单词（baseUrl 驼峰），键名不带连字符，解码无需
// json tag（对照 jwt-client 的例外）。appid/secret 留空视为未配置：
// 登录接口按「微信登录失败」分支失败关闭，不发起任何对外请求。
// BaseURL 缺省 https://api.weixin.qq.com，测试注入 httptest server
// 时改写它。
type Wechat struct {
	// Appid 小程序 AppID（mp.weixin.qq.com → 开发管理 → 开发设置）。
	Appid string
	// Secret 小程序 AppSecret，与 AppID 配对使用。
	Secret string
	// BaseURL 微信 API 基地址，缺省取默认值。
	BaseURL string
}

// DefaultTrustedProxies 是 extend.trustedProxies 未配置时的取值：本地回环
// （本地直连形态，go run / pnpm dev）+ Docker 默认 bridge 网段（compose
// 形态，caddy 容器 → app 容器的流量源地址）。正式服务器前置网关（openresty）
// 的流量经 caddy 转发后源地址也在 172.16.0.0/12 内。
var DefaultTrustedProxies = []string{"127.0.0.1", "172.16.0.0/12"}

// TrustedProxies gin 可信代理网段列表（R2-5 部署加固移交项，R2-Z 落地）。
//
//	extend:
//	  trustedProxies:
//	    - 127.0.0.1
//	    - 172.16.0.0/12
//
// 影响 gin 的 c.ClientIP() 对 X-Forwarded-For 的解析：仅当请求来自可信
// 网段时才采信 XFF 头（收集页限速 key、请求日志 IP 均依赖 ClientIP）。
// gin 默认信任所有来源，外部伪造 XFF 每个请求可铸造一个新限速 key、
// 并让限速窗口 map 无界增长。
//
// 未配置（nil）取 DefaultTrustedProxies；显式配置空列表 [] 表示不信任
// 任何代理（ClientIP 一律回落 RemoteIP，经网关部署时不要这样配）。
type TrustedProxies = []string

// ResolveTrustedProxies 返回生效的可信网段：未配置取默认值。
func ResolveTrustedProxies() []string {
	if ExtConfig.TrustedProxies == nil {
		return DefaultTrustedProxies
	}
	return ExtConfig.TrustedProxies
}

// DefaultInboundQPS is the limit applied when nothing is configured. It is the
// value that used to be hard-coded in the middleware, so an existing deployment
// that adds nothing to settings.yml keeps the behaviour it already had.
const DefaultInboundQPS = 200

// RateLimit 全局入站限流。
//
//	extend:
//	  ratelimit:
//	    inboundqps: 200   # 每秒入站请求上限；填 0 关闭限流
//
// The threshold used to live in common/middleware/sentinel.go as a constant,
// which made 200 QPS the ceiling of every deployment with nothing in the
// configuration to reveal it.
type RateLimit struct {
	// InboundQPS caps inbound requests per second across the process.
	//
	// Absent means DefaultInboundQPS, zero disables the limiter, and a positive
	// value is the threshold. The pointer is what separates "not configured"
	// from "configured to zero" - the two need different answers and a plain
	// float64 cannot tell them apart.
	InboundQPS *float64
}

// Threshold reports the limit to apply. Zero means no limiting.
func (r RateLimit) Threshold() float64 {
	if r.InboundQPS == nil {
		return DefaultInboundQPS
	}
	return *r.InboundQPS
}

type AMap struct {
	Key string
}

// FileStore 对象存储。上传接口的 source 参数决定走哪一家：2 是阿里云，3 是七牛。
// 没有填的那一家在被请求时返回明确错误，而不是上传到别处或者崩溃。
//
// common/file_store 里还实现了华为云 OBS，但上传接口没有对应的 source 取值，
// 所以这里也不为它提供配置。
type FileStore struct {
	AliYun ObjectStore
	QiNiu  ObjectStore
}

type ObjectStore struct {
	Endpoint        string
	AccessKeyID     string
	AccessKeySecret string
	BucketName      string
}

// Configured reports whether enough was filled in to attempt a connection.
func (o ObjectStore) Configured() bool {
	return o.Endpoint != "" && o.AccessKeyID != "" && o.AccessKeySecret != "" && o.BucketName != ""
}

// Default budgets for a graceful shutdown, in seconds. Each applies to the
// matching field of extend.shutdown when that field is absent, and together
// they are what the process spent before the section existed - so a deployment
// that configures nothing keeps the shutdown it already had.
//
// The drain default is zero deliberately. The three budgets are spent one
// after the other, and once their sum reaches the orchestrator's stop grace
// period the process is killed part-way through its cleanup callbacks, which
// is worse than not draining at all. `docker stop` allows ten seconds by
// default and 5+3 already leaves little room, so a non-zero default here would
// slow down every existing shutdown to buy something only a load balancer that
// polls /ready can collect.
const (
	DefaultDrainSeconds   = 0
	DefaultServerSeconds  = 5
	DefaultCleanupSeconds = 3
)

// Shutdown is how long a graceful shutdown may spend, stage by stage.
//
//	extend:
//	  shutdown:
//	    drain: 0
//	    server: 5
//	    cleanup: 3
//	    grace: 30
//
// Every field is a pointer for the reason RateLimit.InboundQPS is: nil means
// "not configured" and takes the default, while a value that was written down
// is taken literally, zero included. Without that separation `server: 0` - do
// not wait for in-flight requests, which is a reasonable thing to ask under a
// very short grace period - could not be said at all, and `drain: 0` would
// have to mean something different from `server: 0` in the same section.
type Shutdown struct {
	// Drain is how long to keep serving normally after a stop signal arrives.
	// Throughout it /ready answers 503 and keep-alive is switched off, which
	// is what gives whatever routes traffic here time to stop routing it
	// before the listener closes. Zero is no window: the readiness flip and
	// the listener closing are then microseconds apart and nothing observes
	// the first.
	//
	// What the window is worth depends on who does the removing and on what
	// basis; the package comment in common/health has the two cases, and they
	// do not want the same value.
	Drain *int
	// Server is how long the server waits for in-flight requests once the
	// listener is closed.
	Server *int
	// Cleanup is how long the BeforeExit callbacks get after that.
	Cleanup *int
	// Grace is the stop grace period the orchestrator gives this process -
	// `docker stop --timeout`, or terminationGracePeriodSeconds. Nothing reads
	// it during a shutdown; it exists so start-up can say whether the budget
	// fits inside it. Absent means no comparison is made, because the
	// reference values differ threefold between runtimes and a fixed threshold
	// would warn about configurations that are correct.
	Grace *int
}

// ShutdownBudget is what a shutdown will actually spend, in seconds, after the
// fallbacks have been applied.
type ShutdownBudget struct {
	Drain   int
	Server  int
	Cleanup int
	// Grace is zero when extend.shutdown.grace was not configured.
	Grace int
}

// Budget resolves the configured section into the values that will be spent.
//
// A negative is refused rather than corrected. A wait cannot be negative, so
// there is no reading of one to honour, and quietly turning it into zero would
// be the failure this whole section exists to remove: written down, accepted,
// and not what happens. It is returned as an error rather than reported here
// so that the rule can be checked without ending the process.
func (s Shutdown) Budget() (ShutdownBudget, error) {
	var negative []string
	for _, f := range []struct {
		name  string
		value *int
	}{
		{"drain", s.Drain},
		{"server", s.Server},
		{"cleanup", s.Cleanup},
		{"grace", s.Grace},
	} {
		if f.value != nil && *f.value < 0 {
			negative = append(negative, fmt.Sprintf("%s: %d", f.name, *f.value))
		}
	}
	if len(negative) > 0 {
		return ShutdownBudget{}, fmt.Errorf(
			"extend.shutdown was given a negative number of seconds (%s); "+
				"a wait cannot be negative, and 0 is how to say \"do not wait\"",
			strings.Join(negative, ", "))
	}

	return ShutdownBudget{
		Drain:   budgetSeconds(s.Drain, DefaultDrainSeconds),
		Server:  budgetSeconds(s.Server, DefaultServerSeconds),
		Cleanup: budgetSeconds(s.Cleanup, DefaultCleanupSeconds),
		Grace:   budgetSeconds(s.Grace, 0),
	}, nil
}

func budgetSeconds(configured *int, fallback int) int {
	if configured != nil {
		return *configured
	}
	return fallback
}

// Total is the whole of the shutdown, since the three stages run one after the
// other.
func (b ShutdownBudget) Total() int { return b.Drain + b.Server + b.Cleanup }

// Overrun reports how many seconds have to be found for the budget to fit
// inside the configured grace period. It is zero when no grace period was
// configured and when the budget already fits.
//
// Fitting means strictly less: the grace period is when SIGKILL is sent, so a
// budget that ends exactly then leaves the last callback no time to return.
func (b ShutdownBudget) Overrun() int {
	if b.Grace <= 0 || b.Total() < b.Grace {
		return 0
	}
	return b.Total() - b.Grace + 1
}
