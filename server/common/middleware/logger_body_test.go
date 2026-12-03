package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
)

// serveWithLogger runs one request through the logger middleware and returns
// what the handler saw, with logger.enableddb set as given.
func serveWithLogger(t testing.TB, enabledDB bool, method, body string) string {
	t.Helper()

	prev := config.LoggerConfig.EnabledDB
	config.LoggerConfig.EnabledDB = enabledDB
	t.Cleanup(func() { config.LoggerConfig.EnabledDB = prev })

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(LoggerToFile())

	var seen string
	handler := func(c *gin.Context) {
		b, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Errorf("handler could not read the body: %v", err)
		}
		seen = string(b)
		c.Status(http.StatusOK)
	}
	r.Handle(method, "/probe", handler)

	req := httptest.NewRequest(method, "/probe", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(httptest.NewRecorder(), req)
	return seen
}

// The middleware rewrites Request.Body so it can log the parameters. Whatever
// else it does, the handler has to receive the request the client sent - all
// of it, whether or not the operation log is on, and whether or not the body
// is longer than what gets logged.
func TestHandlerStillSeesTheWholeBody(t *testing.T) {
	cases := []struct {
		name      string
		enabledDB bool
		body      string
	}{
		{"log off, short body", false, `{"username":"admin"}`},
		{"log on, short body", true, `{"username":"admin"}`},
		{"log off, empty body", false, ""},
		{"log on, empty body", true, ""},
		// Longer than operParamLimit: the logged copy is truncated, the body is not.
		{"log on, body past the limit", true, strings.Repeat("x", operParamLimit+4096)},
		{"log off, body past the limit", false, strings.Repeat("y", operParamLimit+4096)},
		// Exactly at the boundary, where a fencepost error would show.
		{"log on, body exactly at the limit", true, strings.Repeat("z", operParamLimit)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
				if got := serveWithLogger(t, c.enabledDB, method, c.body); got != c.body {
					t.Errorf("%s: handler saw %d bytes, the client sent %d",
						method, len(got), len(c.body))
				}
			}
		})
	}
}

// The body is read for one reason - operParam on the operation log row - and
// that row is only written when logger.enableddb is on. With it off, reading
// the body is a copy of every request made and thrown away, and a file upload
// is a POST like any other: 16MB of upload allocated about 67MB here.
//
// Allocation counts are deterministic across machines; wall-clock is not.
func TestBodyIsNotCopiedWhenTheOperationLogIsOff(t *testing.T) {
	const size = 1 << 20
	body := strings.Repeat("x", size)

	prev := config.LoggerConfig.EnabledDB
	config.LoggerConfig.EnabledDB = false
	t.Cleanup(func() { config.LoggerConfig.EnabledDB = prev })

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(LoggerToFile())
	r.POST("/probe", func(c *gin.Context) { c.Status(http.StatusOK) })

	payload := []byte(body)
	run := func() {
		req := httptest.NewRequest(http.MethodPost, "/probe", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(httptest.NewRecorder(), req)
	}

	var before, after uint64
	before = heapAllocs()
	run()
	after = heapAllocs()

	// The handler never reads the body, so a request that does not copy it
	// should allocate far less than the body's size. The old middleware
	// allocated about four times the body.
	if grew := after - before; grew > size/2 {
		t.Errorf("a %d-byte request allocated %d bytes with the operation log off; "+
			"the body should not be read when nothing consumes it", size, grew)
	}
}

func heapAllocs() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.TotalAlloc
}

// 云账号接口（F12）的 POST/PUT 请求体携带客户 AK/SK 明文，操作日志的
// oper_param 不得记录（PRD §7：任何日志不得出现明文）：readOperParam 对该
// 路径只回占位文案且不消费 body——handler 仍从原 body 完整读取。
func TestCloudAccountBodyIsRedactedForTheOperationLog(t *testing.T) {
	const body = `{"accessKey":"whatever-fake-ak","secretKey":"whatever-fake-sk","customerId":7}`

	gin.SetMode(gin.ReleaseMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/cloud-account", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	if got := readOperParam(c, api.GetRequestLogger(c)); got != operParamRedacted {
		t.Fatalf("云账号接口的 operParam 应为占位文案，得到 %q", got)
	}
	// body 未被消费：handler 仍能读到完整请求体。
	b, err := io.ReadAll(c.Request.Body)
	if err != nil {
		t.Fatalf("handler could not read the body: %v", err)
	}
	if string(b) != body {
		t.Fatalf("handler 应能读到完整 body，读回长度 %d", len(b))
	}

	// 非敏感路径行为不变：原样记录。
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodPost, "/probe", strings.NewReader(body))
	c2.Request.Header.Set("Content-Type", "application/json")
	if got := readOperParam(c2, api.GetRequestLogger(c2)); got != body {
		t.Fatalf("普通路径应原样记录参数，得到长度 %d", len(got))
	}
}

// 云资源接口（F13/F14，R2-11）的请求体不含凭据（只有 resourceId/salePrice），
// 不在脱敏前缀 /api/v1/cloud-account 内：操作日志照常记录参数——确认脱敏
// 挡板的前缀匹配不误伤本路由。
func TestCloudResourceBodyIsNotRedacted(t *testing.T) {
	const body = `{"resourceId":1,"salePrice":88.5}`

	gin.SetMode(gin.ReleaseMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/cloud-resource/price", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	if got := readOperParam(c, api.GetRequestLogger(c)); got != body {
		t.Fatalf("云资源接口的 operParam 应原样记录，得到 %q", got)
	}
}
