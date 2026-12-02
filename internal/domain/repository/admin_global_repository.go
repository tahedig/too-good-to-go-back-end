package repository

import (
	"context"
	"errors"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

var ErrAdminGlobalNotFound = errors.New("admin global entity not found")

type AdminGlobalListQuery struct {
	Search     string
	Status     string
	Page       int
	Limit      int
	StoreID    string
	VendorID   string
	Date       string
	CategoryID int16
}

type AdminOfferPage struct {
	Items   []model.AdminOffer
	Total   int
	Page    int
	Limit   int
	Summary model.AdminOfferSummary
}

type AdminOrderPage struct {
	Items   []model.AdminGlobalOrder
	Total   int
	Page    int
	Limit   int
	Summary model.AdminOrderSummary
}

type AdminCustomerPage struct {
	Items   []model.AdminCustomer
	Total   int
	Page    int
	Limit   int
	Summary model.AdminCustomerSummary
}

type AdminGlobalRepository interface {
	ListOffers(ctx context.Context, q AdminGlobalListQuery) (*AdminOfferPage, error)
	ListOrders(ctx context.Context, q AdminGlobalListQuery) (*AdminOrderPage, error)
	ListCustomers(ctx context.Context, q AdminGlobalListQuery) (*AdminCustomerPage, error)
	GetOrder(ctx context.Context, id string) (*model.AdminOrderDetail, error)
	GetCustomer(ctx context.Context, id string) (*model.AdminCustomerProfile, error)
	ListCustomerOrders(ctx context.Context, id, search, status string, page, limit int) (*AdminOrderPage, error)
}
