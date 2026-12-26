package router

import (
	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
	middlewareinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware/interface"
)

func registerStoreReviews(r *gin.Engine, h handlerinterface.StoreReviewHandler, authMW middlewareinterface.AuthMiddleware) {
	if h == nil {
		return
	}
	r.GET("/stores/:id/reviews", h.List)

	order := r.Group("/orders/:id/review")
	if authMW == nil {
		order.Use(func(c *gin.Context) {
			_ = c.Error(exception.NewUnauthorized("authentication required"))
			c.Abort()
		})
	} else {
		order.Use(authMW.Authenticate(), authMW.RequireRoles(enum.RoleCustomer))
	}
	order.GET("", h.Get)
	order.POST("", h.Create)
	order.PATCH("", h.Update)
	order.DELETE("", h.Delete)
}
