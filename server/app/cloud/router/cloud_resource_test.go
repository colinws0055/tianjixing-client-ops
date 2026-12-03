package router

import (
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
)

// TestCloudResourceRoutesMounted /v1/cloud-resource 两条路由经 initRouter
// 真实挂载（权限标识 cloud:resource:list|price 的载体，sys_api 种子在
// R2-M 写入）。JWT 中间件此处只取闭包不执行，零值结构体即可。
func TestCloudResourceRoutesMounted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	initRouter(r, &jwt.GinJWTMiddleware{})

	want := map[string]bool{
		"GET /api/v1/cloud-resource":       false,
		"PUT /api/v1/cloud-resource/price": false,
	}
	for _, route := range r.Routes() {
		k := route.Method + " " + route.Path
		if _, ok := want[k]; ok {
			want[k] = true
		}
	}
	for k, found := range want {
		if !found {
			t.Errorf("路由未挂载：%s", k)
		}
	}
}
