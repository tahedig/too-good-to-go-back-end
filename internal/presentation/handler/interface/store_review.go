package handlerinterface

import "github.com/gin-gonic/gin"

type StoreReviewHandler interface {
	List(*gin.Context)
	ListForAdmin(*gin.Context)
	Get(*gin.Context)
	Create(*gin.Context)
	Update(*gin.Context)
	Delete(*gin.Context)
}
