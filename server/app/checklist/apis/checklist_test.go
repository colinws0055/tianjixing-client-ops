package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// serveWithRequireProjectId 用 RequireProjectId 包住一个记录型 handler，
// 返回 HTTP 码、业务码（响应体 code 字段）与 handler 是否被执行。
//
// 项目约定 response.Error 的 HTTP 状态恒为 200，真实错误码在响应体 code 字段里。
func serveWithRequireProjectId(t *testing.T, target string) (httpCode int, bizCode int, reached bool) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/", RequireProjectId(), func(c *gin.Context) {
		reached = true
		c.Status(http.StatusOK)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	r.ServeHTTP(w, req)

	var body struct {
		Code int `json:"code"`
	}
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: decode body: %v", target, err)
		}
	}
	return w.Code, body.Code, reached
}

func TestRequireProjectIdRejectsMissingOrInvalid(t *testing.T) {
	cases := []string{
		"/",               // 缺失
		"/?projectId=",    // 空值
		"/?projectId=0",   // 非正数
		"/?projectId=-3",  // 负数
		"/?projectId=abc", // 非数字
	}
	for _, target := range cases {
		_, biz, reached := serveWithRequireProjectId(t, target)
		if biz != http.StatusBadRequest {
			t.Errorf("%s: business code = %d, want 400", target, biz)
		}
		if reached {
			t.Errorf("%s: handler reached, query must be stopped", target)
		}
	}
}

func TestRequireProjectIdAcceptsPositive(t *testing.T) {
	_, biz, reached := serveWithRequireProjectId(t, "/?projectId=7")
	if !reached || biz == http.StatusBadRequest {
		t.Errorf("reached = %v business code = %d, want reached and not 400", reached, biz)
	}
}
