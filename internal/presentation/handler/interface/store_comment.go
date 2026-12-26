package handlerinterface

import "github.com/gin-gonic/gin"

type StoreCommentHandler interface {
	List(*gin.Context)
	Get(*gin.Context)
	Create(*gin.Context)
	Update(*gin.Context)
	Delete(*gin.Context)
	Like(*gin.Context)
	Unlike(*gin.Context)
	Report(*gin.Context)
	Reply(*gin.Context)
}
