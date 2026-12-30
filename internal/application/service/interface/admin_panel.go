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

type AdminTicketPage struct {
	Items   []model.AdminTicket      `json:"items"`
	Total   int                      `json:"total"`
	Page    int                      `json:"page"`
	Limit   int                      `json:"limit"`
	Summary model.AdminTicketSummary `json:"summary"`
}

type AdminPanelService interface {
	ListPlans(context.Context, int, int) (*AdminPage[model.AdminPlan], error)
	SavePlan(context.Context, model.AdminPlan, model.AdminAudit) (*model.AdminPlan, error)
	UpdatePlan(context.Context, int16, model.AdminPlanUpdate, model.AdminAudit) (*model.AdminPlan, error)
	ListSubscriptions(context.Context, string, string, int, int) (*AdminPage[model.AdminSubscription], error)
	ReviewSubscription(context.Context, string, string, string, model.AdminAudit) (*model.AdminSubscription, error)
	GetFinanceOverview(context.Context, string) (*model.AdminFinanceOverview, error)
	GetFinanceReport(context.Context, string) (*model.AdminFinanceReport, error)
	ListTransactions(context.Context, string, int, int) (*AdminPage[model.AdminTransaction], error)
	ListSettlements(context.Context, string, string, int, int) (*AdminPage[model.AdminSettlement], error)
	ReviewSettlement(context.Context, string, string, string, string, model.AdminAudit) (*model.AdminSettlement, error)
	GetCommission(context.Context) (*model.AdminCommission, error)
	SetCommission(context.Context, *float64, []model.AdminCommissionOverride, model.AdminAudit) (*model.AdminCommission, error)
	ListTickets(context.Context, string, string, int, int) (*AdminTicketPage, error)
	GetTicket(context.Context, string) (*model.AdminTicket, error)
	UpdateTicket(context.Context, string, string, string, model.AdminAudit) (*model.AdminTicket, error)
	ListSettings(context.Context) (*model.AdminSettings, error)
	UpdateSetting(context.Context, string, json.RawMessage, model.AdminAudit) (*model.AdminSetting, error)
	UpdateSettings(context.Context, map[string]json.RawMessage, model.AdminAudit) (*model.AdminSettings, error)
	ListActivity(context.Context, string, int, int) (*AdminPage[model.AdminActivity], error)
}
