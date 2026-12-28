package handlerinterface

import "github.com/gin-gonic/gin"

type NotificationHandler interface {
	List(*gin.Context)
}
