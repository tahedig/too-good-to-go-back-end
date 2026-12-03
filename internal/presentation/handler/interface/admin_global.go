package handlerinterface

import "github.com/gin-gonic/gin"

type AdminGlobalHandler interface {
	ListOffers(c *gin.Context)
	ListOrders(c *gin.Context)
	ListCustomers(c *gin.Context)
	GetOrder(c *gin.Context)
	GetCustomer(c *gin.Context)
	ListCustomerOrders(c *gin.Context)
}
