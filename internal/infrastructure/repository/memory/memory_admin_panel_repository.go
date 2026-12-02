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

func (r *AdminPanelRepository) ListSubscriptions(_ context.Context, status string, page, limit int) ([]model.AdminSubscription, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminSubscription, 0, len(r.subscriptions))
	for _, v := range r.subscriptions {
		if status == "" || v.Status == status {
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) ReviewSubscription(_ context.Context, id, status, note string, audit model.AdminAudit) (*model.AdminSubscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.subscriptions {
		if r.subscriptions[i].ID == id {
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
		if item.Status != "completed" {
			continue
		}
		out.GrossRevenue += item.ItemsTotal
		out.PlatformCommission += item.CommissionAmount
		out.VendorPayouts += item.VendorPayout
		out.CompletedOrders++
	}
	for _, item := range r.settlements {
		if item.Status == "pending" {
			out.PendingSettlements += item.Amount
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

func (r *AdminPanelRepository) ListSettlements(_ context.Context, status string, page, limit int) ([]model.AdminSettlement, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminSettlement, 0, len(r.settlements))
	for _, v := range r.settlements {
		if status == "" || v.Status == status {
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) ReviewSettlement(_ context.Context, id, status, bankReference, reason string, audit model.AdminAudit) (*model.AdminSettlement, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.settlements {
		if r.settlements[i].ID == id {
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

func (r *AdminPanelRepository) SetCommission(_ context.Context, defaultRate *float64, categoryID *int16, rate *float64, audit model.AdminAudit) (*model.AdminCommission, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if defaultRate != nil {
		r.commission.DefaultRate = *defaultRate
		setting := r.settings["commission_default_percent"]
		setting.Value, setting.UpdatedAt = *defaultRate, time.Now().UTC()
		r.settings[setting.Key] = setting
	}
	if categoryID != nil && rate != nil {
		found := false
		for i := range r.commission.Categories {
			if r.commission.Categories[i].CategoryID == *categoryID {
				r.commission.Categories[i].Rate, r.commission.Categories[i].UpdatedAt = *rate, time.Now().UTC()
				found = true
			}
		}
		if !found {
			r.commission.Categories = append(r.commission.Categories, model.AdminCategoryRate{CategoryID: *categoryID, Rate: *rate, UpdatedAt: time.Now().UTC()})
		}
	}
	r.addAuditLocked(audit)
	out := r.commission
	out.Categories = append([]model.AdminCategoryRate(nil), out.Categories...)
	return &out, nil
}

func (r *AdminPanelRepository) ListTickets(_ context.Context, status string, page, limit int) ([]model.AdminTicket, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminTicket, 0, len(r.tickets))
	for _, v := range r.tickets {
		if status == "" || v.Status == status {
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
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

func (r *AdminPanelRepository) ListSettings(_ context.Context) ([]model.AdminSetting, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.AdminSetting, 0, len(r.settings))
	for _, item := range r.settings {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	return items, nil
}

func (r *AdminPanelRepository) UpdateSetting(_ context.Context, key string, value json.RawMessage, audit model.AdminAudit) (*model.AdminSetting, error) {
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

func (r *AdminPanelRepository) ListActivity(_ context.Context, page, limit int) ([]model.AdminActivity, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := append([]model.AdminActivity(nil), r.activities...)
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return paginateAdminPanel(items, page, limit), len(items), nil
}

func (r *AdminPanelRepository) addAuditLocked(a model.AdminAudit) {
	now := time.Now().UTC()
	r.activities = append(r.activities, model.AdminActivity{
		ID: uuid.NewString(), AdminName: "Admin", Action: a.Action, EntityType: a.EntityType,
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
