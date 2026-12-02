package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/pkg/validation"
)

type adminPanelService struct {
	repo repository.AdminPanelRepository
}

func NewAdminPanelService(repo repository.AdminPanelRepository) serviceinterface.AdminPanelService {
	return &adminPanelService{repo: repo}
}

func adminPanelPage[T any](items []T, total, page, limit int) *serviceinterface.AdminPage[T] {
	return &serviceinterface.AdminPage[T]{Items: items, Total: total, Page: page, Limit: limit}
}

func parsePanelPage(page, limit int) (int, int, error) {
	page, limit, fields := ParseAdminPagination(page, limit)
	if page > 1_000_000 {
		fields = append(fields, exception.FieldError{Field: "page", Message: "must not exceed 1000000"})
	}
	if len(fields) != 0 {
		return page, limit, exception.NewBadRequest("invalid pagination", fields)
	}
	return page, limit, nil
}

func (s *adminPanelService) ListPlans(ctx context.Context, page, limit int) (*serviceinterface.AdminPage[model.AdminPlan], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repo.ListPlans(ctx, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) SavePlan(ctx context.Context, plan model.AdminPlan, audit model.AdminAudit) (*model.AdminPlan, error) {
	var fields []exception.FieldError
	if strings.TrimSpace(plan.Code) == "" {
		fields = append(fields, exception.FieldError{Field: "code", Message: "is required"})
	}
	if len(plan.Code) > 80 {
		fields = append(fields, exception.FieldError{Field: "code", Message: "must be 80 characters or fewer"})
	}
	if strings.TrimSpace(plan.NameFa) == "" {
		fields = append(fields, exception.FieldError{Field: "name_fa", Message: "is required"})
	}
	if plan.MonthlyPrice < 0 {
		fields = append(fields, exception.FieldError{Field: "monthly_price", Message: "must be non-negative"})
	}
	if plan.CommissionRate < 0 || plan.CommissionRate > 100 {
		fields = append(fields, exception.FieldError{Field: "commission_rate", Message: "must be between 0 and 100"})
	}
	if plan.MaxStores < 1 {
		fields = append(fields, exception.FieldError{Field: "max_stores", Message: "must be positive"})
	}
	if plan.MaxActiveOffers < 1 {
		fields = append(fields, exception.FieldError{Field: "max_active_offers", Message: "must be positive"})
	}
	if plan.DurationDays < 1 {
		fields = append(fields, exception.FieldError{Field: "duration_days", Message: "must be positive"})
	}
	if len(fields) > 0 {
		return nil, exception.NewBadRequest("invalid plan", fields)
	}
	plan.Code = strings.TrimSpace(plan.Code)
	plan.NameFa = strings.TrimSpace(plan.NameFa)
	if plan.ID == 0 {
		audit.Action = "plan.create"
	} else {
		audit.Action = "plan.update"
	}
	audit.EntityType = "subscription_plan"
	audit.EntityID = fmt.Sprint(plan.ID)
	audit.Details = map[string]any{"code": plan.Code}
	updated, err := s.repo.SavePlan(ctx, plan, audit)
	if err != nil {
		return nil, panelRepoError(err)
	}
	return updated, nil
}

func (s *adminPanelService) ListSubscriptions(ctx context.Context, status string, page, limit int) (*serviceinterface.AdminPage[model.AdminSubscription], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	if status != "" && !oneOf(status, "pending_review", "active", "expired", "rejected", "cancelled") {
		return nil, exception.NewBadRequest("invalid subscription status", []exception.FieldError{{Field: "status", Message: "must be a valid subscription status"}})
	}
	items, total, err := s.repo.ListSubscriptions(ctx, status, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) ReviewSubscription(ctx context.Context, id, status, note string, audit model.AdminAudit) (*model.AdminSubscription, error) {
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	if !oneOf(status, "active", "rejected", "cancelled") {
		return nil, exception.NewBadRequest("invalid subscription status", []exception.FieldError{{Field: "status", Message: "must be active, rejected, or cancelled"}})
	}
	audit.Action, audit.EntityType, audit.EntityID = "subscription.review", "vendor_subscription", id
	audit.Details = map[string]any{"status": status, "note": note}
	row, err := s.repo.ReviewSubscription(ctx, id, status, strings.TrimSpace(note), audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) GetFinanceOverview(ctx context.Context, period string) (*model.AdminFinanceOverview, error) {
	period = strings.TrimSpace(period)
	if period == "" {
		period = "month"
	}
	if !oneOf(period, "week", "month", "quarter") {
		return nil, exception.NewBadRequest("invalid period", []exception.FieldError{{Field: "period", Message: "must be week, month, or quarter"}})
	}
	row, err := s.repo.GetFinanceOverview(ctx, period)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return row, nil
}

func (s *adminPanelService) GetFinanceReport(ctx context.Context, period string) (*model.AdminFinanceReport, error) {
	period = strings.TrimSpace(period)
	if period == "" {
		period = "month"
	}
	if !oneOf(period, "week", "month", "quarter") {
		return nil, exception.NewBadRequest("invalid report period", []exception.FieldError{{Field: "period", Message: "must be week, month, or quarter"}})
	}
	row, err := s.repo.GetFinanceReport(ctx, period)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return row, nil
}

func (s *adminPanelService) ListTransactions(ctx context.Context, search string, page, limit int) (*serviceinterface.AdminPage[model.AdminTransaction], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	search, fields := NormalizeAdminSearch(search)
	if len(fields) > 0 {
		return nil, exception.NewBadRequest("invalid transaction search", fields)
	}
	items, total, err := s.repo.ListTransactions(ctx, EscapeAdminSearch(search), page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) ListSettlements(ctx context.Context, status string, page, limit int) (*serviceinterface.AdminPage[model.AdminSettlement], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	if status != "" && !oneOf(status, "pending", "approved", "paid", "rejected") {
		return nil, exception.NewBadRequest("invalid settlement status", []exception.FieldError{{Field: "status", Message: "must be pending, approved, paid, or rejected"}})
	}
	items, total, err := s.repo.ListSettlements(ctx, status, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) ReviewSettlement(ctx context.Context, id, status, bankReference, reason string, audit model.AdminAudit) (*model.AdminSettlement, error) {
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	if !oneOf(status, "approved", "paid", "rejected") {
		return nil, exception.NewBadRequest("invalid settlement status", []exception.FieldError{{Field: "status", Message: "must be approved, paid, or rejected"}})
	}
	if status == "rejected" && strings.TrimSpace(reason) == "" {
		return nil, exception.NewBadRequest("rejection reason is required", []exception.FieldError{{Field: "rejection_reason", Message: "is required when rejecting"}})
	}
	audit.Action, audit.EntityType, audit.EntityID = "settlement.review", "payout_request", id
	audit.Details = map[string]any{"status": status, "bank_reference": bankReference, "rejection_reason": reason}
	row, err := s.repo.ReviewSettlement(ctx, id, status, strings.TrimSpace(bankReference), strings.TrimSpace(reason), audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) GetCommission(ctx context.Context) (*model.AdminCommission, error) {
	row, err := s.repo.GetCommission(ctx)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return row, nil
}

func (s *adminPanelService) SetCommission(ctx context.Context, defaultRate *float64, categoryID *int16, rate *float64, audit model.AdminAudit) (*model.AdminCommission, error) {
	if (defaultRate == nil) == (categoryID == nil || rate == nil) {
		return nil, exception.NewBadRequest("provide either default_rate or category_id and rate", nil)
	}
	if defaultRate != nil && (*defaultRate < 0 || *defaultRate > 100) {
		return nil, exception.NewBadRequest("invalid default commission", []exception.FieldError{{Field: "default_rate", Message: "must be between 0 and 100"}})
	}
	if rate != nil && (*rate < 0 || *rate > 100) {
		return nil, exception.NewBadRequest("invalid category commission", []exception.FieldError{{Field: "rate", Message: "must be between 0 and 100"}})
	}
	audit.Action, audit.EntityType = "commission.update", "commission"
	if defaultRate != nil {
		audit.EntityID = "default"
		audit.Details = map[string]any{"rate": *defaultRate}
	} else {
		if *categoryID < 1 {
			return nil, exception.NewBadRequest("invalid category_id", []exception.FieldError{{Field: "category_id", Message: "must be positive"}})
		}
		audit.EntityID = fmt.Sprint(*categoryID)
		audit.Details = map[string]any{"rate": *rate}
	}
	row, err := s.repo.SetCommission(ctx, defaultRate, categoryID, rate, audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) ListTickets(ctx context.Context, status string, page, limit int) (*serviceinterface.AdminPage[model.AdminTicket], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	if status != "" && !oneOf(status, "open", "in_progress", "resolved") {
		return nil, exception.NewBadRequest("invalid ticket status", []exception.FieldError{{Field: "status", Message: "must be open, in_progress, or resolved"}})
	}
	items, total, err := s.repo.ListTickets(ctx, status, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) GetTicket(ctx context.Context, id string) (*model.AdminTicket, error) {
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	row, err := s.repo.GetTicket(ctx, id)
	return row, panelRepoError(err)
}

func (s *adminPanelService) UpdateTicket(ctx context.Context, id, status, message string, audit model.AdminAudit) (*model.AdminTicket, error) {
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	if status != "" && !oneOf(status, "open", "in_progress", "resolved") {
		return nil, exception.NewBadRequest("invalid ticket status", []exception.FieldError{{Field: "status", Message: "must be open, in_progress, or resolved"}})
	}
	if status == "" && strings.TrimSpace(message) == "" {
		return nil, exception.NewBadRequest("ticket update is empty", nil)
	}
	audit.Action, audit.EntityType, audit.EntityID = "ticket.update", "support_ticket", id
	audit.Details = map[string]any{"status": status, "message_added": strings.TrimSpace(message) != ""}
	row, err := s.repo.UpdateTicket(ctx, id, status, strings.TrimSpace(message), audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) ListSettings(ctx context.Context) ([]model.AdminSetting, error) {
	rows, err := s.repo.ListSettings(ctx)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return rows, nil
}

func (s *adminPanelService) UpdateSetting(ctx context.Context, key string, value json.RawMessage, audit model.AdminAudit) (*model.AdminSetting, error) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 100 {
		return nil, exception.NewBadRequest("invalid setting key", []exception.FieldError{{Field: "key", Message: "must contain 1 to 100 characters"}})
	}
	if len(value) == 0 || !json.Valid(value) {
		return nil, exception.NewBadRequest("invalid setting value", []exception.FieldError{{Field: "value", Message: "must be a valid JSON value"}})
	}
	switch key {
	case "support_phone":
		var phone string
		if err := json.Unmarshal(value, &phone); err != nil {
			return nil, exception.NewBadRequest("invalid support phone", []exception.FieldError{{Field: "support_phone", Message: "must be a string"}})
		}
		if _, err := validation.NormalizePhone(phone); err != nil {
			return nil, exception.NewBadRequest("invalid support phone", []exception.FieldError{{Field: "support_phone", Message: "must be a valid phone number"}})
		}
	case "cancel_window_hours":
		var hours int
		if err := json.Unmarshal(value, &hours); err != nil || hours < 0 || hours > 72 {
			return nil, exception.NewBadRequest("invalid cancellation window", []exception.FieldError{{Field: "cancel_window_hours", Message: "must be an integer between 0 and 72"}})
		}
	case "maintenance_mode":
		var enabled bool
		if err := json.Unmarshal(value, &enabled); err != nil {
			return nil, exception.NewBadRequest("invalid maintenance mode", []exception.FieldError{{Field: "maintenance_mode", Message: "must be a boolean"}})
		}
	default:
		return nil, exception.NewBadRequest("unknown setting", []exception.FieldError{{Field: "key", Message: "must be a supported platform setting"}})
	}
	audit.Action, audit.EntityType, audit.EntityID = "setting.update", "platform_setting", key
	var decoded any
	_ = json.Unmarshal(value, &decoded)
	audit.Details = map[string]any{"value": decoded}
	row, err := s.repo.UpdateSetting(ctx, key, value, audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) ListActivity(ctx context.Context, page, limit int) (*serviceinterface.AdminPage[model.AdminActivity], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repo.ListActivity(ctx, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func panelRepoError(err error) error {
	if errors.Is(err, repository.ErrAdminPanelNotFound) {
		return exception.NewNotFound("admin resource not found")
	}
	if err != nil {
		return exception.NewInternalServer(err)
	}
	return nil
}

func validPublicID(id string) bool { _, err := uuid.Parse(id); return err == nil }
func badPublicID(field string) error {
	return exception.NewBadRequest("invalid public ID", []exception.FieldError{{Field: field, Message: "must be a UUID"}})
}
func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}
