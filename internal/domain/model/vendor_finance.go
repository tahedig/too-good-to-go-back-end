package model

import "time"

// SubscriptionPlan mirrors subscription_plans.
type SubscriptionPlan struct {
	ID              int16
	Code            string
	NameFa          string
	MonthlyPrice    int64
	CommissionRate  float64
	MaxStores       int16
	MaxActiveOffers int16
	DurationDays    int16
	IsActive        bool
}

// VendorSubscription mirrors vendor_subscriptions joined with subscription_plans.
type VendorSubscription struct {
	ID             string
	PlanID         int16
	PlanCode       string
	PlanNameFa     string
	CommissionRate float64
	Status         string
	PricePaid      int64
	StartsAt       *time.Time
	EndsAt         *time.Time
	ReviewNote     string
	CreatedAt      time.Time
}

// VendorFinanceOverview summarizes revenue, commission, payouts, and current plan.
type VendorFinanceOverview struct {
	GrossRevenue     int64
	Commission       int64
	NetRevenue       int64
	PaidAmount       int64
	PendingPayout    int64
	AvailableBalance int64
	CurrentPlan      *SubscriptionPlan
	ActiveSub        *VendorSubscription
}

// VendorTransaction represents a completed/paid order's financial entry.
type VendorTransaction struct {
	OrderID          string
	OrderNumber      string
	StoreID          string
	StoreName        string
	GrossAmount      int64
	CommissionRate   float64
	CommissionAmount int64
	NetAmount        int64
	Status           string
	CreatedAt        time.Time
}

// VendorFinanceFilter filters transactions and settlements.
type VendorFinanceFilter struct {
	StorePublicID string
	From          *time.Time
	To            *time.Time
	Status        string
	Page          int
	Limit         int
}

// VendorTransactionPage is a paginated list of transactions.
type VendorTransactionPage struct {
	Transactions []VendorTransaction
	TotalItems   int
}

// VendorPayoutRequest mirrors payout_requests.
type VendorPayoutRequest struct {
	ID              string
	StoreID         *string
	StoreName       string
	Amount          int64
	Status          string
	AccountHolder   string
	IBAN            string
	BankReference   string
	RejectionReason string
	PaidAt          *time.Time
	CreatedAt       time.Time
}

// VendorSettlementPage is a paginated list of payout requests / settlements.
type VendorSettlementPage struct {
	Settlements []VendorPayoutRequest
	TotalItems  int
}

// CreatePayoutRequestInput carries validated fields to create a payout request.
type CreatePayoutRequestInput struct {
	StorePublicID string
	Amount        int64
	AccountHolder string
	IBAN          string
}
