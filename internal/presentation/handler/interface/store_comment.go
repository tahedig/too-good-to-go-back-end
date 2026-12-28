package handlerinterface

import "github.com/gin-gonic/gin"

type StoreCommentHandler interface {
	List(*gin.Context)
	ListForAdmin(*gin.Context)
	Get(*gin.Context)
	GetForAdmin(*gin.Context)
	Create(*gin.Context)
	Update(*gin.Context)
	Delete(*gin.Context)
	Like(*gin.Context)
	Unlike(*gin.Context)
	Report(*gin.Context)
	Reply(*gin.Context)
	ListReportsForOwner(*gin.Context)
	ListReportsForAdmin(*gin.Context)
	ReviewReport(*gin.Context)
}
