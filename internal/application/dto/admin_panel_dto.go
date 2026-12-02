package dto

import (
	"encoding/json"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type AdminPageResponse[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

type AdminPlanRequest struct {
	Code            string  `json:"code"`
	NameFa          string  `json:"name_fa"`
	Description     *string `json:"description"`
	MonthlyPrice    int64   `json:"monthly_price"`
	CommissionRate  float64 `json:"commission_rate"`
	MaxStores       int16   `json:"max_stores"`
	MaxActiveOffers int16   `json:"max_active_offers"`
	DurationDays    int16   `json:"duration_days"`
	IsActive        bool    `json:"is_active"`
}

type AdminReviewRequest struct {
	Status          string `json:"status"`
	Note            string `json:"note"`
	BankReference   string `json:"bank_reference"`
	RejectionReason string `json:"rejection_reason"`
}

type AdminCommissionRequest struct {
	DefaultRate *float64 `json:"default_rate"`
	CategoryID  *int16   `json:"category_id"`
	Rate        *float64 `json:"rate"`
}

type AdminTicketUpdateRequest struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type AdminSettingRequest struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

type AdminSettingsUpdateRequest struct {
	SupportPhone      *string `json:"support_phone"`
	CancelWindowHours *int    `json:"cancel_window_hours"`
	MaintenanceMode   *bool   `json:"maintenance_mode"`
}

type AdminPlanListResponse = AdminPageResponse[model.AdminPlan]
type AdminSubscriptionListResponse = AdminPageResponse[model.AdminSubscription]
type AdminTransactionListResponse = AdminPageResponse[model.AdminTransaction]
type AdminSettlementListResponse = AdminPageResponse[model.AdminSettlement]
type AdminTicketListResponse = AdminPageResponse[model.AdminTicket]
type AdminActivityListResponse = AdminPageResponse[model.AdminActivity]
