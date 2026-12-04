package serviceinterface

import (
	"context"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
)

// VendorFinanceQuery filters finance list endpoints.
type VendorFinanceQuery struct {
	StoreID string
	From    *time.Time
	To      *time.Time
	Status  string
	Page    int
	Limit   int
}

// VendorFinanceService handles vendor financial overview, transactions, plans, and payouts.
type VendorFinanceService interface {
	GetOverview(ctx context.Context, vendorUserID, storeID string) (*dto.VendorFinanceOverviewResponse, error)
	ListTransactions(ctx context.Context, vendorUserID string, q VendorFinanceQuery) (*dto.VendorFinanceTransactionsResponse, error)
	ListPlans(ctx context.Context, vendorUserID string) (*dto.VendorFinancePlansResponse, error)
	RequestPlanUpgrade(ctx context.Context, vendorUserID string, req dto.PlanUpgradeRequest) (*dto.VendorSubscriptionDTO, error)
	ListSettlements(ctx context.Context, vendorUserID string, q VendorFinanceQuery) (*dto.VendorFinanceSettlementsResponse, error)
	RequestPayout(ctx context.Context, vendorUserID string, req dto.CreatePayoutRequest) (*dto.VendorSettlementDTO, error)
}
