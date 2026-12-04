package repository

import (
	"context"
	"errors"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

var (
	ErrVendorNotFound           = errors.New("vendor profile not found")
	ErrSubscriptionPlanNotFound = errors.New("subscription plan not found")
	ErrInsufficientBalance      = errors.New("requested payout exceeds available balance")
)

// VendorFinanceRepository handles vendor financial overview, transactions, plans, and payouts.
type VendorFinanceRepository interface {
	GetOverview(ctx context.Context, vendorUserID, storePublicID string) (*model.VendorFinanceOverview, error)
	ListTransactions(ctx context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorTransactionPage, error)
	ListPlans(ctx context.Context, vendorUserID string) ([]model.SubscriptionPlan, *model.VendorSubscription, []model.VendorSubscription, error)
	CreatePlanUpgradeRequest(ctx context.Context, vendorUserID string, planID int16, planCode string) (*model.VendorSubscription, error)
	ListSettlements(ctx context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorSettlementPage, error)
	CreatePayoutRequest(ctx context.Context, vendorUserID string, input model.CreatePayoutRequestInput) (*model.VendorPayoutRequest, error)
}
