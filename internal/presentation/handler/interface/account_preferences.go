package handlerinterface

import "github.com/gin-gonic/gin"

type AccountPreferencesHandler interface {
	Get(c *gin.Context)
	Update(c *gin.Context)
}
