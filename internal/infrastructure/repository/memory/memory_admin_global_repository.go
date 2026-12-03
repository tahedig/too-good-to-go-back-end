package memory

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type AdminGlobalRepository struct {
	mu        sync.RWMutex
	offers    []model.AdminOffer
	orders    []model.AdminGlobalOrder
	customers []model.AdminCustomer
}

func NewAdminGlobalRepository() *AdminGlobalRepository {
	return &AdminGlobalRepository{
		offers:    []model.AdminOffer{},
		orders:    []model.AdminGlobalOrder{},
		customers: []model.AdminCustomer{},
	}
}

var _ repository.AdminGlobalRepository = (*AdminGlobalRepository)(nil)

func (r *AdminGlobalRepository) AddOffer(item model.AdminOffer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.offers = append(r.offers, item)
}

func (r *AdminGlobalRepository) AddOrder(item model.AdminGlobalOrder) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.orders = append(r.orders, item)
}

func (r *AdminGlobalRepository) AddCustomer(item model.AdminCustomer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.customers = append(r.customers, item)
}

func (r *AdminGlobalRepository) ListOffers(_ context.Context, q repository.AdminGlobalListQuery) (*repository.AdminOfferPage, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	all := append([]model.AdminOffer(nil), r.offers...)
	summary := model.AdminOfferSummary{}
	for _, offer := range all {
		if q.CategoryID > 0 && offer.CategoryID != q.CategoryID {
			continue
		}
		summary.Total++
		if offer.Status == "active" {
			summary.ActiveOffers++
			summary.AvailablePacks += offer.QuantityAvailable
		}
		switch offer.Status {
		case "draft":
			summary.Draft++
		case "active":
			summary.Active++
		case "inactive":
			summary.Inactive++
		case "sold_out":
			summary.SoldOut++
		case "expired":
			summary.Expired++
		case "cancelled":
			summary.Cancelled++
		}
	}
	filtered := make([]model.AdminOffer, 0)
	for _, offer := range all {
		if q.CategoryID > 0 && offer.CategoryID != q.CategoryID {
			continue
		}
		if q.Status == "active" && offer.Status != "active" {
			continue
		}
		if q.Status == "inactive" && offer.Status == "active" {
			continue
		}
		if q.Status != "" && q.Status != "active" && q.Status != "inactive" && offer.Status != q.Status {
			continue
		}
		if !containsAny(q.Search, offer.Title, offer.StoreName, offer.OwnerName) {
			continue
		}
		filtered = append(filtered, offer)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].CreatedAt.After(filtered[j].CreatedAt) })
	items, total := paginate(filtered, q.Page, q.Limit)
	return &repository.AdminOfferPage{Items: items, Total: total, Page: q.Page, Limit: q.Limit, Summary: summary}, nil
}

func (r *AdminGlobalRepository) ListOrders(_ context.Context, q repository.AdminGlobalListQuery) (*repository.AdminOrderPage, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	all := append([]model.AdminGlobalOrder(nil), r.orders...)
	summary := model.AdminOrderSummary{}
	for _, order := range all {
		if q.StoreID != "" && order.StoreID != q.StoreID {
			continue
		}
		if q.VendorID != "" && order.VendorID != q.VendorID {
			continue
		}
		if q.Date != "" && order.CreatedAt.In(time.FixedZone("Asia/Tehran", 3*60*60+30*60)).Format("2006-01-02") != q.Date {
			continue
		}
		summary.Total++
		if order.Status == "pending_payment" || order.Status == "paid" || order.Status == "ready" {
			summary.ActiveReservations++
			summary.ReservedPacks += order.Quantity
		}
		if order.Status != "cancelled" && order.Status != "expired" {
			summary.TotalValue += order.TotalAmount
		}
		switch order.Status {
		case "pending_payment":
			summary.PendingPayment++
			summary.Active++
		case "paid":
			summary.Paid++
			summary.Active++
		case "ready":
			summary.Ready++
			summary.Active++
		case "completed":
			summary.Completed++
		case "cancelled":
			summary.Cancelled++
		case "expired":
			summary.Expired++
		case "no_show":
			summary.NoShow++
		}
	}
	filtered := make([]model.AdminGlobalOrder, 0)
	for _, order := range all {
		if q.Status == "active" && order.Status != "pending_payment" && order.Status != "paid" && order.Status != "ready" {
			continue
		}
		if q.Status != "" && q.Status != "active" && order.Status != q.Status {
			continue
		}
		if !containsAny(q.Search, order.ID, order.StoreName, order.CustomerName, order.CustomerPhone, order.CustomerID) {
			continue
		}
		filtered = append(filtered, order)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].CreatedAt.After(filtered[j].CreatedAt) })
	items, total := paginate(filtered, q.Page, q.Limit)
	return &repository.AdminOrderPage{Items: items, Total: total, Page: q.Page, Limit: q.Limit, Summary: summary}, nil
}

func (r *AdminGlobalRepository) ListCustomers(_ context.Context, q repository.AdminGlobalListQuery) (*repository.AdminCustomerPage, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	all := append([]model.AdminCustomer(nil), r.customers...)
	summary := model.AdminCustomerSummary{}
	for _, customer := range all {
		summary.Total++
		switch customer.Status {
		case "active":
			summary.Active++
		case "suspended":
			summary.Suspended++
		}
	}
	filtered := make([]model.AdminCustomer, 0)
	for _, customer := range all {
		customer.RegisteredAt = customer.CreatedAt
		customer.IsActive = customer.Status == "active"
		customer.ReservationValue = customer.TotalSpent
		if q.Status != "" && customer.Status != q.Status {
			continue
		}
		if !containsAny(q.Search, customer.Name, customer.Phone) {
			continue
		}
		filtered = append(filtered, customer)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].CreatedAt.After(filtered[j].CreatedAt) })
	items, total := paginate(filtered, q.Page, q.Limit)
	return &repository.AdminCustomerPage{Items: items, Total: total, Page: q.Page, Limit: q.Limit, Summary: summary}, nil
}

func (r *AdminGlobalRepository) GetOrder(_ context.Context, id string) (*model.AdminOrderDetail, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, order := range r.orders {
		if order.ID == id {
			delivery := "not_delivered"
			switch order.Status {
			case "pending_payment", "paid":
				delivery = "pending"
			case "ready":
				delivery = "ready_for_pickup"
			case "completed":
				delivery = "delivered"
			case "cancelled", "expired", "no_show":
				delivery = "not_delivered"
			}
			return &model.AdminOrderDetail{
				ID: order.ID, Status: order.Status, Quantity: order.Quantity,
				StoreID: order.StoreID, StoreName: order.StoreName,
				CustomerID: order.CustomerID, FinalTotal: order.TotalAmount,
				DeliveryStatus: delivery, CreatedAt: order.CreatedAt,
				Items: []model.AdminOrderDetailItem{},
			}, nil
		}
	}
	return nil, repository.ErrAdminGlobalNotFound
}

func (r *AdminGlobalRepository) GetCustomer(_ context.Context, id string) (*model.AdminCustomerProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, customer := range r.customers {
		if customer.ID == id {
			return &model.AdminCustomerProfile{
				ID: customer.ID, Name: customer.Name, Phone: customer.Phone,
				Status: customer.Status, RegisteredAt: customer.CreatedAt,
				OrderCount: customer.TotalOrders, TotalSpent: customer.TotalSpent,
			}, nil
		}
	}
	return nil, repository.ErrAdminGlobalNotFound
}

func (r *AdminGlobalRepository) ListCustomerOrders(_ context.Context, id, search, status string, page, limit int) (*repository.AdminOrderPage, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	found := false
	for _, customer := range r.customers {
		if customer.ID == id {
			found = true
			break
		}
	}
	if !found {
		return nil, repository.ErrAdminGlobalNotFound
	}
	filtered := make([]model.AdminGlobalOrder, 0)
	for _, order := range r.orders {
		if order.CustomerID != id {
			continue
		}
		if status != "" && status != "active" && order.Status != status {
			continue
		}
		if status == "active" && (order.Status != "pending_payment" && order.Status != "paid" && order.Status != "ready") {
			continue
		}
		if !containsAny(search, order.ID, order.StoreName, order.CustomerName) {
			continue
		}
		filtered = append(filtered, order)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].CreatedAt.After(filtered[j].CreatedAt) })
	items, total := paginate(filtered, page, limit)
	return &repository.AdminOrderPage{Items: items, Total: total, Page: page, Limit: limit}, nil
}

func containsAny(search string, values ...string) bool {
	if search == "" {
		return true
	}
	search = strings.ToLower(search)
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), search) {
			return true
		}
	}
	return false
}

func paginate[T any](items []T, page, limit int) ([]T, int) {
	total := len(items)
	start := (page - 1) * limit
	if start < 0 || start > total {
		start = total
	}
	end := start + limit
	if end < start || end > total {
		end = total
	}
	return items[start:end], total
}
