package handlerinterface

import "github.com/gin-gonic/gin"

// VendorFinanceHandler handles vendor finance HTTP endpoints.
type VendorFinanceHandler interface {
	GetOverview(c *gin.Context)
	ListTransactions(c *gin.Context)
	ListPlans(c *gin.Context)
	RequestPlanUpgrade(c *gin.Context)
	ListSettlements(c *gin.Context)
	RequestPayout(c *gin.Context)
}
