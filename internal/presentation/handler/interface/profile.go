package handlerinterface

import "github.com/gin-gonic/gin"

// ProfileHandler serves the authenticated customer's profile and preferred location.
type ProfileHandler interface {
	GetProfile(c *gin.Context)
	UpdateProfile(c *gin.Context)
	GetLocation(c *gin.Context)
	UpdateLocation(c *gin.Context)
}
