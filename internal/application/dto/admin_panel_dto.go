package dto

import (
	"encoding/json"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type AdminPageResponse[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

type AdminPlanRequest struct {
	Code              string  `json:"code,omitempty"`
	Name              string  `json:"name"`
	Description       *string `json:"description"`
	MonthlyPrice      int64   `json:"monthly_price"`
	CommissionPercent float64 `json:"commission_percent"`
	MaxProducts       int16   `json:"max_products"`
	MaxStores         int16   `json:"max_stores,omitempty"`
	DurationDays      int16   `json:"duration_days,omitempty"`
	IsActive          *bool   `json:"is_active,omitempty"`
}

type AdminPlanUpdateRequest struct {
	Name              *string  `json:"name"`
	Description       *string  `json:"description"`
	MonthlyPrice      *int64   `json:"monthly_price"`
	CommissionPercent *float64 `json:"commission_percent"`
	MaxProducts       *int16   `json:"max_products"`
	Code              *string  `json:"code"`
	MaxStores         *int16   `json:"max_stores"`
	DurationDays      *int16   `json:"duration_days"`
	IsActive          *bool    `json:"is_active"`
}

type AdminRejectSettlementRequest struct {
	Reason string `json:"reason"`
}
type AdminCompleteSettlementRequest struct {
	ReferenceCode string `json:"reference_code"`
}

type AdminCommissionOverrideRequest struct {
	CategoryID int16    `json:"category_id"`
	Percent    *float64 `json:"percent"`
}
type AdminCommissionRequest struct {
	DefaultPercent    *float64                         `json:"default_percent"`
	CategoryOverrides []AdminCommissionOverrideRequest `json:"category_overrides"`
}

type AdminTicketUpdateRequest struct {
	Status string `json:"status"`
	Reply  string `json:"reply"`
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

type AdminPlanResponse struct {
	ID                int16     `json:"id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	Description       *string   `json:"description,omitempty"`
	MonthlyPrice      int64     `json:"monthly_price"`
	CommissionPercent float64   `json:"commission_percent"`
	MaxProducts       int16     `json:"max_products"`
	MaxStores         int16     `json:"max_stores"`
	DurationDays      int16     `json:"duration_days"`
	IsActive          bool      `json:"is_active"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type AdminPlanListResponse = AdminPageResponse[model.AdminPlan]
type AdminSubscriptionListResponse = AdminPageResponse[model.AdminSubscription]
type AdminTransactionListResponse = AdminPageResponse[model.AdminTransaction]
type AdminSettlementListResponse = AdminPageResponse[model.AdminSettlement]
type AdminTicketListResponse struct {
	Items   []model.AdminTicket      `json:"items"`
	Total   int                      `json:"total"`
	Page    int                      `json:"page"`
	Limit   int                      `json:"limit"`
	Summary model.AdminTicketSummary `json:"summary"`
}
type AdminActivityListResponse = AdminPageResponse[model.AdminActivity]
