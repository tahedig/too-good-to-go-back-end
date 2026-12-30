package memory

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type AdminPanelRepository struct {
	mu            sync.RWMutex
	plans         map[int16]model.AdminPlan
	subscriptions []model.AdminSubscription
	transactions  []model.AdminTransaction
	settlements   []model.AdminSettlement
	tickets       map[string]model.AdminTicket
	settings      map[string]model.AdminSetting
	activities    []model.AdminActivity
	commission    model.AdminCommission
	nextPlanID    int16
}

func NewAdminPanelRepository() *AdminPanelRepository {
	now := time.Now().UTC()
	return &AdminPanelRepository{
		plans:   make(map[int16]model.AdminPlan),
		tickets: make(map[string]model.AdminTicket),
		settings: map[string]model.AdminSetting{
			"commission_default_percent": {Key: "commission_default_percent", Value: 15, UpdatedAt: now},
			"support_phone":              {Key: "support_phone", Value: "02100000000", UpdatedAt: now},
			"cancel_window_hours":        {Key: "cancel_window_hours", Value: 24, UpdatedAt: now},
			"maintenance_mode":           {Key: "maintenance_mode", Value: false, UpdatedAt: now},
		},
		commission: model.AdminCommission{DefaultRate: 15, Categories: []model.AdminCategoryRate{}},
		nextPlanID: 1,
	}
}

var _ repository.AdminPanelRepository = (*AdminPanelRepository)(nil)

func validateAdminAudit(audit model.AdminAudit) error {
	if strings.TrimSpace(audit.AdminPublicID) == "" {
		return repository.ErrAdminPublicUserNotFound
	}
	return nil
}

func (r *AdminPanelRepository) AddSubscription(item model.AdminSubscription) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.subscriptions = append(r.subscriptions, item)
}
func (r *AdminPanelRepository) AddTransaction(item model.AdminTransaction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.transactions = append(r.transactions, item)
}
func (r *AdminPanelRepository) AddSettlement(item model.AdminSettlement) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.settlements = append(r.settlements, item)
}
func (r *AdminPanelRepository) AddTicket(item model.AdminTicket) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tickets[item.ID] = item
}

func (r *AdminPanelRepository) ListPlans(_ context.Context, page, limit int) ([]model.AdminPlan, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminPlan, 0, len(r.plans))
	for _, v := range r.plans {
		items = append(items, v)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) SavePlan(_ context.Context, item model.AdminPlan, audit model.AdminAudit) (*model.AdminPlan, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if item.ID == 0 {
		item.ID = r.nextPlanID
		r.nextPlanID++
	}
	item.UpdatedAt = time.Now().UTC()
	if item.CreatedAt.IsZero() {
		item.CreatedAt = item.UpdatedAt
	}
	r.plans[item.ID] = item
	audit.EntityID = jsonID(int(item.ID))
	r.addAuditLocked(audit)
	copy := item
	return &copy, nil
}

func (r *AdminPanelRepository) UpdatePlan(_ context.Context, id int16, update model.AdminPlanUpdate, audit model.AdminAudit) (*model.AdminPlan, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.plans[id]
	if !ok {
		return nil, repository.ErrAdminPanelNotFound
	}
	if update.Code != nil {
		item.Code = *update.Code
	}
	if update.NameFa != nil {
		item.NameFa = *update.NameFa
	}
	if update.Description != nil {
		item.Description = update.Description
	}
	if update.MonthlyPrice != nil {
		item.MonthlyPrice = *update.MonthlyPrice
	}
	if update.CommissionRate != nil {
		item.CommissionRate = *update.CommissionRate
	}
	if update.MaxStores != nil {
		item.MaxStores = *update.MaxStores
	}
	if update.MaxActiveOffers != nil {
		item.MaxActiveOffers = *update.MaxActiveOffers
	}
	if update.DurationDays != nil {
		item.DurationDays = *update.DurationDays
	}
	if update.IsActive != nil {
		item.IsActive = *update.IsActive
	}
	item.UpdatedAt = time.Now().UTC()
	r.plans[id] = item
	r.addAuditLocked(audit)
	copy := item
	return &copy, nil
}

func (r *AdminPanelRepository) ListSubscriptions(_ context.Context, status, search string, page, limit int) ([]model.AdminSubscription, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminSubscription, 0, len(r.subscriptions))
	for _, v := range r.subscriptions {
		if (status == "" || v.Status == status) && (search == "" || strings.Contains(strings.ToLower(v.VendorName+" "+v.PlanName+" "+v.PlanCode), strings.ToLower(strings.ReplaceAll(search, `\\`, ``)))) {
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) ReviewSubscription(_ context.Context, id, status, note string, audit model.AdminAudit) (*model.AdminSubscription, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.subscriptions {
		if r.subscriptions[i].ID == id {
			if r.subscriptions[i].Status != "pending_review" {
				return nil, repository.ErrAdminPanelConflict
			}
			now := time.Now().UTC()
			if status == "active" {
				for j := range r.subscriptions {
					if j != i && r.subscriptions[j].VendorName == r.subscriptions[i].VendorName && r.subscriptions[j].Status == "active" {
						r.subscriptions[j].Status = "expired"
					}
				}
				r.subscriptions[i].StartsAt = &now
			}
			r.subscriptions[i].Status, r.subscriptions[i].ReviewNote = status, &note
			r.subscriptions[i].CreatedAt = r.subscriptions[i].CreatedAt.UTC()
			r.addAuditLocked(audit)
			row := r.subscriptions[i]
			return &row, nil
		}
	}
	return nil, repository.ErrAdminPanelNotFound
}

func (r *AdminPanelRepository) GetFinanceOverview(_ context.Context, period string) (*model.AdminFinanceOverview, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := &model.AdminFinanceOverview{Period: period, DailyRevenue: []model.AdminFinanceDaily{}}
	for _, item := range r.transactions {
		if item.Status != "paid" && item.Status != "ready" && item.Status != "completed" && item.Status != "no_show" {
			continue
		}
		out.GrossRevenue += item.TotalAmount
		out.PlatformCommission += item.CommissionAmount
		out.VendorPayouts += item.VendorPayout
		out.CompletedOrders++
	}
	for _, item := range r.settlements {
		if item.Status == "pending" || item.Status == "approved" {
			out.PendingSettlements += item.Amount
			out.PendingSettlementCount++
		}
	}
	for _, item := range r.subscriptions {
		if item.Status == "active" {
			out.ActiveSubscriptions++
		}
	}
	return out, nil
}

func (r *AdminPanelRepository) GetFinanceReport(ctx context.Context, period string) (*model.AdminFinanceReport, error) {
	overview, err := r.GetFinanceOverview(ctx, period)
	if err != nil {
		return nil, err
	}
	return &model.AdminFinanceReport{
		Period: period, GrossSales: overview.GrossRevenue,
		PlatformCommission: overview.PlatformCommission,
		DailyRevenue:       []model.AdminFinanceDaily{},
	}, nil
}

func (r *AdminPanelRepository) ListTransactions(_ context.Context, search string, page, limit int) ([]model.AdminTransaction, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := append([]model.AdminTransaction(nil), r.transactions...)
	if search != "" {
		filtered := make([]model.AdminTransaction, 0)
		needle := strings.ToLower(search)
		for _, item := range items {
			if strings.Contains(strings.ToLower(item.ID), needle) ||
				strings.Contains(strings.ToLower(item.Type), needle) ||
				strings.Contains(strings.ToLower(item.Reference), needle) ||
				strings.Contains(strings.ToLower(item.CustomerName), needle) ||
				strings.Contains(strings.ToLower(item.StoreName), needle) {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CompletedAt.After(items[j].CompletedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) ListSettlements(_ context.Context, status, search string, page, limit int) ([]model.AdminSettlement, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminSettlement, 0, len(r.settlements))
	for _, v := range r.settlements {
		store := ""
		if v.StoreName != nil {
			store = *v.StoreName
		}
		ref := ""
		if v.BankReference != nil {
			ref = *v.BankReference
		}
		iban := ""
		if v.IBAN != nil {
			iban = *v.IBAN
		}
		if (status == "" || v.Status == status) && (search == "" || strings.Contains(strings.ToLower(v.VendorName+" "+store+" "+ref+" "+iban), strings.ToLower(strings.ReplaceAll(search, `\\`, ``)))) {
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) ReviewSettlement(_ context.Context, id, status, bankReference, reason string, audit model.AdminAudit) (*model.AdminSettlement, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.settlements {
		if r.settlements[i].ID == id {
			expected := "pending"
			if status == "paid" {
				expected = "approved"
			}
			if r.settlements[i].Status != expected {
				return nil, repository.ErrAdminPanelConflict
			}
			item := &r.settlements[i]
			item.Status = status
			if bankReference != "" {
				item.BankReference = &bankReference
			}
			if reason != "" {
				item.RejectionReason = &reason
			}
			now := time.Now().UTC()
			item.ReviewedAt = &now
			if status == "paid" {
				item.PaidAt = &now
			}
			r.addAuditLocked(audit)
			copy := *item
			return &copy, nil
		}
	}
	return nil, repository.ErrAdminPanelNotFound
}

func (r *AdminPanelRepository) GetCommission(_ context.Context) (*model.AdminCommission, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := r.commission
	out.Categories = append([]model.AdminCategoryRate(nil), out.Categories...)
	return &out, nil
}

func (r *AdminPanelRepository) SetCommission(_ context.Context, defaultRate *float64, overrides []model.AdminCommissionOverride, audit model.AdminAudit) (*model.AdminCommission, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if defaultRate != nil {
		r.commission.DefaultRate = *defaultRate
		setting := r.settings["commission_default_percent"]
		setting.Value, setting.UpdatedAt = *defaultRate, time.Now().UTC()
		r.settings[setting.Key] = setting
	}
	for _, override := range overrides {
		found := -1
		for i := range r.commission.Categories {
			if r.commission.Categories[i].CategoryID == override.CategoryID {
				found = i
				break
			}
		}
		if override.Percent == nil {
			if found >= 0 {
				r.commission.Categories = append(r.commission.Categories[:found], r.commission.Categories[found+1:]...)
			}
		} else if found >= 0 {
			r.commission.Categories[found].Rate = *override.Percent
			r.commission.Categories[found].UpdatedAt = time.Now().UTC()
		} else {
			r.commission.Categories = append(r.commission.Categories, model.AdminCategoryRate{CategoryID: override.CategoryID, Rate: *override.Percent, UpdatedAt: time.Now().UTC()})
		}
	}
	r.addAuditLocked(audit)
	out := r.commission
	out.Categories = append([]model.AdminCategoryRate(nil), out.Categories...)
	return &out, nil
}

func (r *AdminPanelRepository) ListTickets(_ context.Context, status, search string, page, limit int) ([]model.AdminTicket, int, model.AdminTicketSummary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var summary model.AdminTicketSummary
	items := make([]model.AdminTicket, 0, len(r.tickets))
	for _, v := range r.tickets {
		switch v.Status {
		case "open":
			summary.Open++
		case "in_progress":
			summary.InProgress++
		case "resolved":
			summary.Resolved++
		}
		if (status == "" || v.Status == status) && (search == "" || strings.Contains(strings.ToLower(v.Subject+" "+v.Body+" "+v.UserName), strings.ToLower(strings.ReplaceAll(search, `\\`, ``)))) {
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), summary, nil
}

func (r *AdminPanelRepository) GetTicket(_ context.Context, id string) (*model.AdminTicket, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.tickets[id]
	if !ok {
		return nil, repository.ErrAdminPanelNotFound
	}
	item.Messages = append([]model.AdminTicketMessage(nil), item.Messages...)
	return &item, nil
}

func (r *AdminPanelRepository) UpdateTicket(_ context.Context, id, status, message string, audit model.AdminAudit) (*model.AdminTicket, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.tickets[id]
	if !ok {
		return nil, repository.ErrAdminPanelNotFound
	}
	now := time.Now().UTC()
	if status != "" {
		item.Status = status
		item.UpdatedAt = now
	}
	if status == "resolved" {
		item.UpdatedAt = now
	}
	if message != "" {
		item.Messages = append(item.Messages, model.AdminTicketMessage{AuthorName: "Admin", AuthorType: "admin", Body: message, CreatedAt: now})
	}
	r.tickets[id] = item
	r.addAuditLocked(audit)
	return &item, nil
}

func (r *AdminPanelRepository) ListSettings(_ context.Context) (*model.AdminSettings, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := &model.AdminSettings{}
	if item, ok := r.settings["support_phone"]; ok {
		if v, ok := item.Value.(string); ok {
			out.SupportPhone = v
		}
	}
	if item, ok := r.settings["cancel_window_hours"]; ok {
		switch v := item.Value.(type) {
		case float64:
			out.CancelWindowHours = int(v)
		case int:
			out.CancelWindowHours = v
		}
	}
	if item, ok := r.settings["maintenance_mode"]; ok {
		if v, ok := item.Value.(bool); ok {
			out.MaintenanceMode = v
		}
		out.UpdatedAt = item.UpdatedAt
	}
	return out, nil
}

func (r *AdminPanelRepository) UpdateSetting(_ context.Context, key string, value json.RawMessage, audit model.AdminAudit) (*model.AdminSetting, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.settings[key]
	if !ok {
		return nil, repository.ErrAdminPanelNotFound
	}
	var decoded any
	if err := json.Unmarshal(value, &decoded); err != nil {
		return nil, err
	}
	item.Value, item.UpdatedAt = decoded, time.Now().UTC()
	r.settings[key] = item
	r.addAuditLocked(audit)
	return &item, nil
}

func (r *AdminPanelRepository) UpdateSettings(_ context.Context, values map[string]json.RawMessage, audit model.AdminAudit) (*model.AdminSettings, error) {
	if err := validateAdminAudit(audit); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for key, value := range values {
		item, ok := r.settings[key]
		if !ok {
			return nil, repository.ErrAdminPanelNotFound
		}
		var decoded any
		if err := json.Unmarshal(value, &decoded); err != nil {
			return nil, err
		}
		item.Value = decoded
		item.UpdatedAt = now
		r.settings[key] = item
	}
	r.addAuditLocked(audit)
	return r.listSettingsLocked(), nil
}

func (r *AdminPanelRepository) listSettingsLocked() *model.AdminSettings {
	out := &model.AdminSettings{}
	if item, ok := r.settings["support_phone"]; ok {
		if v, ok := item.Value.(string); ok {
			out.SupportPhone = v
		}
		out.UpdatedAt = item.UpdatedAt
	}
	if item, ok := r.settings["cancel_window_hours"]; ok {
		switch v := item.Value.(type) {
		case float64:
			out.CancelWindowHours = int(v)
		case int:
			out.CancelWindowHours = v
		}
	}
	if item, ok := r.settings["maintenance_mode"]; ok {
		if v, ok := item.Value.(bool); ok {
			out.MaintenanceMode = v
		}
	}
	return out
}

func (r *AdminPanelRepository) ListActivity(_ context.Context, search string, page, limit int) ([]model.AdminActivity, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminActivity, 0)
	needle := strings.ToLower(strings.ReplaceAll(search, `\\`, ``))
	for _, item := range r.activities {
		if needle == "" || strings.Contains(strings.ToLower(item.AdminName+" "+item.Action+" "+item.EntityType+" "+item.EntityID), needle) {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) addAuditLocked(a model.AdminAudit) {
	now := time.Now().UTC()
	r.activities = append(r.activities, model.AdminActivity{
		ID: uuid.NewString(), AdminPublicID: a.AdminPublicID, AdminName: "Admin", Action: a.Action, EntityType: a.EntityType,
		EntityID: a.EntityID, Details: a.Details, IP: stringPointer(a.IP), RequestID: stringPointer(a.RequestID), CreatedAt: now,
	})
}

func paginateAdminPanel[T any](items []T, page, limit int) []T {
	start := (page - 1) * limit
	if start >= len(items) {
		return []T{}
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	return append([]T(nil), items[start:end]...)
}

func jsonID(value int) string {
	return strconv.Itoa(value)
}
func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
