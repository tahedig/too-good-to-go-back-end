package handlerinterface

import "github.com/gin-gonic/gin"

// VendorMediaHandler handles authenticated vendor media uploads.
type VendorMediaHandler interface {
	Upload(c *gin.Context)
}
