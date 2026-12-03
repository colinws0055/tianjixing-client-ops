package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/customer/apis"
	"tianjixing/client-ops/app/customer/models"
	dto "tianjixing/client-ops/app/customer/service/dto"
	"tianjixing/client-ops/common/actions"
	"tianjixing/client-ops/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerCustomerRouter)
}

// registerCustomerRouter 客户档案、联系人、时间线与线索转化。
//
// 联系人的新增与编辑走自定义 handler，以便在写入前做手机号全库唯一校验；通用 Create 不做该校验。
// 时间线只读，仅由转化事件写入。
func registerCustomerRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/customer").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		r.GET("", actions.PermissionAction(), actions.Index[models.Customer, dto.CustomerSearch]())
		r.GET("/:id", actions.PermissionAction(), actions.ViewAs[models.Customer, dto.CustomerById, dto.CustomerControl]())
		r.POST("", actions.Create[models.Customer, dto.CustomerControl]())
		r.PUT("", actions.PermissionAction(), actions.Update[models.Customer, dto.CustomerControl]())
		r.DELETE("", actions.PermissionAction(), actions.Delete[models.Customer, dto.CustomerById]())
		r.POST("/convert", actions.PermissionAction(), apis.ConvertLead)
	}
	c := v1.Group("/customer-contact").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		c.GET("", actions.PermissionAction(), actions.Index[models.CustomerContact, dto.ContactSearch]())
		c.POST("", actions.PermissionAction(), apis.CreateContact)
		c.PUT("", actions.PermissionAction(), apis.UpdateContact)
		c.DELETE("", actions.PermissionAction(), actions.Delete[models.CustomerContact, dto.ContactById]())
	}
	t := v1.Group("/customer-timeline").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole())
	{
		t.GET("", actions.PermissionAction(), actions.Index[models.CustomerTimeline, dto.TimelineSearch]())
	}
}
