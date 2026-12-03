package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/project/models"
	dto "tianjixing/client-ops/app/project/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerRepoInfoRouter)
}

// registerRepoInfoRouter 代码仓库登记，全部走通用泛型 Action。
// 挂在 project 包的 routerCheckRole 上，与项目路由同一认证与鉴权链。
func registerRepoInfoRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/repo-info").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.RepoInfo, dto.RepoInfoSearch]())
		r.POST("", actions.Create[models.RepoInfo, dto.RepoInfoControl]())
		r.PUT("", actions.PermissionAction(), actions.Update[models.RepoInfo, dto.RepoInfoControl]())
		r.DELETE("", actions.PermissionAction(), actions.Delete[models.RepoInfo, dto.RepoInfoById]())
	}
}
