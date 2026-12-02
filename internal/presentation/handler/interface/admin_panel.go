package handlerinterface

import "github.com/gin-gonic/gin"

type AdminPanelHandler interface {
	ListPlans(*gin.Context)
	CreatePlan(*gin.Context)
	UpdatePlan(*gin.Context)
	ListSubscriptions(*gin.Context)
	ApproveSubscriptionUpgrade(*gin.Context)
	GetFinanceOverview(*gin.Context)
	GetFinanceReport(*gin.Context)
	ListTransactions(*gin.Context)
	ListSettlements(*gin.Context)
	ApproveSettlement(*gin.Context)
	RejectSettlement(*gin.Context)
	CompleteSettlement(*gin.Context)
	GetCommission(*gin.Context)
	SetCommission(*gin.Context)
	ListTickets(*gin.Context)
	GetTicket(*gin.Context)
	UpdateTicket(*gin.Context)
	ListSettings(*gin.Context)
	UpdateSetting(*gin.Context)
	ListActivity(*gin.Context)
}
