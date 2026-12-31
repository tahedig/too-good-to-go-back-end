package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

var ErrAdminPanelNotFound = errors.New("admin panel entity not found")
var ErrAdminPublicUserNotFound = errors.New("admin public user not found")
var ErrAdminPanelConflict = errors.New("admin panel state conflict")
var ErrAdminCategoryNotFound = errors.New("admin category not found")

type AdminPanelRepository interface {
	ListPlans(context.Context, int, int) ([]model.AdminPlan, int, error)
	SavePlan(context.Context, model.AdminPlan, model.AdminAudit) (*model.AdminPlan, error)
	UpdatePlan(context.Context, int16, model.AdminPlanUpdate, model.AdminAudit) (*model.AdminPlan, error)
	ListSubscriptions(context.Context, string, string, int, int) ([]model.AdminSubscription, int, error)
	ReviewSubscription(context.Context, string, string, string, model.AdminAudit) (*model.AdminSubscription, error)
	GetFinanceOverview(context.Context, string) (*model.AdminFinanceOverview, error)
	GetFinanceReport(context.Context, string) (*model.AdminFinanceReport, error)
	ListTransactions(context.Context, string, int, int) ([]model.AdminTransaction, int, error)
	ListSettlements(context.Context, string, string, int, int) ([]model.AdminSettlement, int, error)
	ReviewSettlement(context.Context, string, string, string, string, model.AdminAudit) (*model.AdminSettlement, error)
	GetCommission(context.Context) (*model.AdminCommission, error)
	SetCommission(context.Context, *float64, []model.AdminCommissionOverride, model.AdminAudit) (*model.AdminCommission, error)
	ListTickets(context.Context, string, string, int, int) ([]model.AdminTicket, int, model.AdminTicketSummary, error)
	GetTicket(context.Context, string) (*model.AdminTicket, error)
	UpdateTicket(context.Context, string, string, string, model.AdminAudit) (*model.AdminTicket, error)
	ListSettings(context.Context) (*model.AdminSettings, error)
	UpdateSetting(context.Context, string, json.RawMessage, model.AdminAudit) (*model.AdminSetting, error)
	UpdateSettings(context.Context, map[string]json.RawMessage, model.AdminAudit) (*model.AdminSettings, error)
	ListActivity(context.Context, string, int, int) ([]model.AdminActivity, int, error)
}
