package router

import (
	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
	middlewareinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware/interface"
)

func registerStoreComments(r *gin.Engine, h handlerinterface.StoreCommentHandler, authMW middlewareinterface.AuthMiddleware) {
	if h == nil {
		return
	}

	const path = "/stores/:id/comments"
	read := r.Group(path)
	if authMW != nil {
		read.Use(authMW.OptionalAuthenticate())
	}
	read.GET("", h.List)
	read.GET("/:commentId", h.Get)

	write := r.Group(path)
	deny := func(c *gin.Context) {
		_ = c.Error(exception.NewUnauthorized("authentication required"))
		c.Abort()
	}
	customer, participant, vendor := deny, deny, deny
	if authMW != nil {
		write.Use(authMW.Authenticate())
		customer = authMW.RequireRoles(enum.RoleCustomer)
		participant = authMW.RequireRoles(enum.RoleCustomer, enum.RoleVendor)
		vendor = authMW.RequireRoles(enum.RoleVendor)
	}
	write.POST("", customer, h.Create)
	write.PATCH("/:commentId", customer, h.Update)
	write.DELETE("/:commentId", customer, h.Delete)
	write.PUT("/:commentId/like", participant, h.Like)
	write.DELETE("/:commentId/like", participant, h.Unlike)
	write.POST("/:commentId/reports", participant, h.Report)
	write.PUT("/:commentId/reply", vendor, h.Reply)
}
