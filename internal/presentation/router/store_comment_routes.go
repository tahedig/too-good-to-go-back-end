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

	comments := r.Group("/stores/:id/comments")
	comments.GET("", h.List)
	comments.GET("/:commentId", h.Get)

	if authMW == nil {
		comments.Use(func(c *gin.Context) {
			_ = c.Error(exception.NewUnauthorized("authentication required"))
			c.Abort()
		})
	} else {
		comments.Use(authMW.Authenticate(), authMW.RequireRoles(enum.RoleCustomer))
	}
	comments.POST("", h.Create)
	comments.PATCH("/:commentId", h.Update)
	comments.DELETE("/:commentId", h.Delete)
}
