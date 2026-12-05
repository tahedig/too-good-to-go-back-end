package handlerinterface

import "github.com/gin-gonic/gin"

// LocationHandler serves public reverse-geocoding and manual location search endpoints.
type LocationHandler interface {
	ReverseGeocode(c *gin.Context)
	Search(c *gin.Context)
}
