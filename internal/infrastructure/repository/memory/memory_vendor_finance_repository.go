package memory

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

// VendorFinanceRepository is an in-memory VendorFinanceRepository for tests and local dev.
type VendorFinanceRepository struct {
	mu           sync.Mutex
	nextID       int64
	plans        []model.SubscriptionPlan
	subs         map[string][]model.VendorSubscription // key: vendorUserID
	payouts      map[string][]model.VendorPayoutRequest
	transactions map[string][]model.VendorTransaction
	stores       map[string]map[string]string // vendorUserID -> storeID -> storeName
}

func NewVendorFinanceRepository() *VendorFinanceRepository {
	return &VendorFinanceRepository{
		nextID: 1,
		plans: []model.SubscriptionPlan{
			{ID: 1, Code: "basic", NameFa: "پایه", MonthlyPrice: 0, CommissionRate: 10, MaxStores: 1, MaxActiveOffers: 5, DurationDays: 30, IsActive: true},
			{ID: 2, Code: "pro", NameFa: "حرفه‌ای", MonthlyPrice: 490000, CommissionRate: 8, MaxStores: 3, MaxActiveOffers: 20, DurationDays: 30, IsActive: true},
			{ID: 3, Code: "enterprise", NameFa: "ویژه", MonthlyPrice: 990000, CommissionRate: 5, MaxStores: 10, MaxActiveOffers: 50, DurationDays: 30, IsActive: true},
		},
		subs:         make(map[string][]model.VendorSubscription),
		payouts:      make(map[string][]model.VendorPayoutRequest),
		transactions: make(map[string][]model.VendorTransaction),
		stores:       make(map[string]map[string]string),
	}
}

var _ repository.VendorFinanceRepository = (*VendorFinanceRepository)(nil)

// SeedTransaction adds a transaction for a vendor in memory tests.
func (r *VendorFinanceRepository) SeedTransaction(vendorUserID string, tx model.VendorTransaction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.transactions[vendorUserID] = append(r.transactions[vendorUserID], tx)
	if r.stores[vendorUserID] == nil {
		r.stores[vendorUserID] = make(map[string]string)
	}
	if tx.StoreID != "" {
		r.stores[vendorUserID][tx.StoreID] = tx.StoreName
	}
}

func (r *VendorFinanceRepository) GetOverview(_ context.Context, vendorUserID, storePublicID string) (*model.VendorFinanceOverview, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if storePublicID != "" {
		if _, ok := r.stores[vendorUserID][storePublicID]; !ok {
			return nil, repository.ErrStoreNotFound
		}
	}
	return r.overviewLocked(vendorUserID, storePublicID), nil
}

func (r *VendorFinanceRepository) overviewLocked(vendorUserID, storePublicID string) *model.VendorFinanceOverview {
	var ov model.VendorFinanceOverview
	for _, tx := range r.transactions[vendorUserID] {
		if storePublicID != "" && tx.StoreID != storePublicID {
			continue
		}
		if tx.Status == "completed" {
			ov.GrossRevenue += tx.GrossAmount
			ov.Commission += tx.CommissionAmount
			ov.NetRevenue += tx.NetAmount
		}
	}
	for _, p := range r.payouts[vendorUserID] {
		if storePublicID != "" && (p.StoreID == nil || *p.StoreID != storePublicID) {
			continue
		}
		switch p.Status {
		case "paid":
			ov.PaidAmount += p.Amount
		case "pending", "approved":
			ov.PendingPayout += p.Amount
		}
	}
	ov.AvailableBalance = ov.NetRevenue - ov.PaidAmount - ov.PendingPayout
	if ov.AvailableBalance < 0 {
		ov.AvailableBalance = 0
	}
	plan := r.plans[0]
	ov.CurrentPlan = &plan
	for i := range r.subs[vendorUserID] {
		s := r.subs[vendorUserID][i]
		if s.Status == "active" {
			cp := s
			ov.ActiveSub = &cp
			for _, p := range r.plans {
				if p.ID == s.PlanID {
					pp := p
					ov.CurrentPlan = &pp
					break
				}
			}
			break
		}
	}
	return &ov
}

func (r *VendorFinanceRepository) ListTransactions(_ context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorTransactionPage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var matched []model.VendorTransaction
	for _, tx := range r.transactions[vendorUserID] {
		if filter.StorePublicID != "" && tx.StoreID != filter.StorePublicID {
			continue
		}
		if filter.Status != "" && tx.Status != filter.Status {
			continue
		}
		if filter.From != nil && tx.CreatedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && tx.CreatedAt.After(*filter.To) {
			continue
		}
		matched = append(matched, tx)
	}
	page, limit := filter.Page, filter.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	total := len(matched)
	start := (page - 1) * limit
	if start >= total {
		return &model.VendorTransactionPage{Transactions: []model.VendorTransaction{}, TotalItems: total}, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	return &model.VendorTransactionPage{Transactions: matched[start:end], TotalItems: total}, nil
}

func (r *VendorFinanceRepository) ListPlans(_ context.Context, vendorUserID string) ([]model.SubscriptionPlan, *model.VendorSubscription, []model.VendorSubscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	plans := append([]model.SubscriptionPlan(nil), r.plans...)
	history := append([]model.VendorSubscription(nil), r.subs[vendorUserID]...)
	var active *model.VendorSubscription
	for i := range history {
		if history[i].Status == "active" {
			cp := history[i]
			active = &cp
			break
		}
	}
	return plans, active, history, nil
}

func (r *VendorFinanceRepository) CreatePlanUpgradeRequest(_ context.Context, vendorUserID string, planID int16, planCode string) (*model.VendorSubscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var chosen *model.SubscriptionPlan
	for i := range r.plans {
		if (planID > 0 && r.plans[i].ID == planID) || (planCode != "" && r.plans[i].Code == planCode) {
			chosen = &r.plans[i]
			break
		}
	}
	if chosen == nil {
		return nil, repository.ErrSubscriptionPlanNotFound
	}
	id := r.nextID
	r.nextID++
	sub := model.VendorSubscription{
		ID:             fmt.Sprintf("00000000-0000-0000-0000-%012d", id),
		PlanID:         chosen.ID,
		PlanCode:       chosen.Code,
		PlanNameFa:     chosen.NameFa,
		CommissionRate: chosen.CommissionRate,
		Status:         "pending_review",
		PricePaid:      chosen.MonthlyPrice,
		CreatedAt:      time.Now().UTC(),
	}
	r.subs[vendorUserID] = append([]model.VendorSubscription{sub}, r.subs[vendorUserID]...)
	return &sub, nil
}

func (r *VendorFinanceRepository) ListSettlements(_ context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorSettlementPage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var matched []model.VendorPayoutRequest
	for _, p := range r.payouts[vendorUserID] {
		if filter.StorePublicID != "" && (p.StoreID == nil || *p.StoreID != filter.StorePublicID) {
			continue
		}
		if filter.Status != "" && p.Status != filter.Status {
			continue
		}
		matched = append(matched, p)
	}
	page, limit := filter.Page, filter.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	total := len(matched)
	start := (page - 1) * limit
	if start >= total {
		return &model.VendorSettlementPage{Settlements: []model.VendorPayoutRequest{}, TotalItems: total}, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	return &model.VendorSettlementPage{Settlements: matched[start:end], TotalItems: total}, nil
}

func (r *VendorFinanceRepository) CreatePayoutRequest(_ context.Context, vendorUserID string, input model.CreatePayoutRequestInput) (*model.VendorPayoutRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var storeName string
	if input.StorePublicID != "" {
		name, ok := r.stores[vendorUserID][input.StorePublicID]
		if !ok {
			return nil, repository.ErrStoreNotFound
		}
		storeName = name
	}
	ov := r.overviewLocked(vendorUserID, input.StorePublicID)
	if input.Amount > ov.AvailableBalance {
		return nil, repository.ErrInsufficientBalance
	}
	id := r.nextID
	r.nextID++
	var sid *string
	if input.StorePublicID != "" {
		s := input.StorePublicID
		sid = &s
	}
	p := model.VendorPayoutRequest{
		ID:            fmt.Sprintf("00000000-0000-0000-0000-%012d", id),
		StoreID:       sid,
		StoreName:     storeName,
		Amount:        input.Amount,
		Status:        "pending",
		AccountHolder: input.AccountHolder,
		IBAN:          input.IBAN,
		CreatedAt:     time.Now().UTC(),
	}
	r.payouts[vendorUserID] = append([]model.VendorPayoutRequest{p}, r.payouts[vendorUserID]...)
	return &p, nil
}
