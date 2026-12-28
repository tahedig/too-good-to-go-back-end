package handlerinterface

import "github.com/gin-gonic/gin"

// ProfileHandler serves the authenticated customer's profile/location and admin profile.
type ProfileHandler interface {
	GetProfile(c *gin.Context)
	UpdateProfile(c *gin.Context)
	GetLocation(c *gin.Context)
	UpdateLocation(c *gin.Context)
	GetAdminProfile(c *gin.Context)
	UpdateAdminProfile(c *gin.Context)
}
