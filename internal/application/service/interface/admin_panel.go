package serviceinterface

import (
	"context"
	"encoding/json"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type AdminPage[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

type AdminPanelService interface {
	ListPlans(context.Context, int, int) (*AdminPage[model.AdminPlan], error)
	SavePlan(context.Context, model.AdminPlan, model.AdminAudit) (*model.AdminPlan, error)
	ListSubscriptions(context.Context, string, int, int) (*AdminPage[model.AdminSubscription], error)
	ReviewSubscription(context.Context, string, string, string, model.AdminAudit) (*model.AdminSubscription, error)
	GetFinanceOverview(context.Context, string) (*model.AdminFinanceOverview, error)
	GetFinanceReport(context.Context, string) (*model.AdminFinanceReport, error)
	ListTransactions(context.Context, string, int, int) (*AdminPage[model.AdminTransaction], error)
	ListSettlements(context.Context, string, int, int) (*AdminPage[model.AdminSettlement], error)
	ReviewSettlement(context.Context, string, string, string, string, model.AdminAudit) (*model.AdminSettlement, error)
	GetCommission(context.Context) (*model.AdminCommission, error)
	SetCommission(context.Context, *float64, *int16, *float64, model.AdminAudit) (*model.AdminCommission, error)
	ListTickets(context.Context, string, int, int) (*AdminPage[model.AdminTicket], error)
	GetTicket(context.Context, string) (*model.AdminTicket, error)
	UpdateTicket(context.Context, string, string, string, model.AdminAudit) (*model.AdminTicket, error)
	ListSettings(context.Context) ([]model.AdminSetting, error)
	UpdateSetting(context.Context, string, json.RawMessage, model.AdminAudit) (*model.AdminSetting, error)
	ListActivity(context.Context, int, int) (*AdminPage[model.AdminActivity], error)
}
