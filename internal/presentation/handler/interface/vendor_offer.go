package handlerinterface

import "github.com/gin-gonic/gin"

// VendorOfferHandler handles vendor offer management HTTP endpoints.
type VendorOfferHandler interface {
	ListOffers(c *gin.Context)
	CreateOffer(c *gin.Context)
	GetOffer(c *gin.Context)
	UpdateOffer(c *gin.Context)
	DeleteOffer(c *gin.Context)
	PublishOffer(c *gin.Context)
	UnpublishOffer(c *gin.Context)
}
