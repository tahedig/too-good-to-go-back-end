package serviceinterface

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type AdminGlobalListInput struct {
	Search   string
	Status   string
	Page     string
	Limit    string
	StoreID  string
	VendorID string
	Date     string
	Category string
}

type AdminGlobalService interface {
	ListOffers(ctx context.Context, in AdminGlobalListInput) (*repository.AdminOfferPage, error)
	ListOrders(ctx context.Context, in AdminGlobalListInput) (*repository.AdminOrderPage, error)
	ListCustomers(ctx context.Context, in AdminGlobalListInput) (*repository.AdminCustomerPage, error)
	GetOrder(ctx context.Context, id string) (*model.AdminOrderDetail, error)
	GetCustomer(ctx context.Context, id string) (*model.AdminCustomerProfile, error)
	ListCustomerOrders(ctx context.Context, id, search, status string, page, limit int) (*repository.AdminOrderPage, error)
}
