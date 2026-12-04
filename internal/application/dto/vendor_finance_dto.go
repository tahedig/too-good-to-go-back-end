package dto

import "time"

// SubscriptionPlanDTO represents an available vendor subscription plan.
type SubscriptionPlanDTO struct {
	ID              int16   `json:"id"`
	Code            string  `json:"code"`
	NameFa          string  `json:"name_fa"`
	MonthlyPrice    int64   `json:"monthly_price"`
	CommissionRate  float64 `json:"commission_rate"`
	MaxStores       int16   `json:"max_stores"`
	MaxActiveOffers int16   `json:"max_active_offers"`
	DurationDays    int16   `json:"duration_days"`
}

// VendorSubscriptionDTO represents a vendor's subscription or upgrade request.
type VendorSubscriptionDTO struct {
	ID             string     `json:"id"`
	PlanID         int16      `json:"plan_id"`
	PlanCode       string     `json:"plan_code"`
	PlanNameFa     string     `json:"plan_name_fa"`
	CommissionRate float64    `json:"commission_rate"`
	Status         string     `json:"status"`
	PricePaid      int64      `json:"price_paid"`
	StartsAt       *time.Time `json:"starts_at,omitempty"`
	EndsAt         *time.Time `json:"ends_at,omitempty"`
	ReviewNote     string     `json:"review_note,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// VendorFinanceOverviewResponse summarizes the vendor's financial metrics.
type VendorFinanceOverviewResponse struct {
	GrossRevenue     int64                  `json:"gross_revenue"`
	Commission       int64                  `json:"commission"`
	NetRevenue       int64                  `json:"net_revenue"`
	PaidAmount       int64                  `json:"paid_amount"`
	PendingPayout    int64                  `json:"pending_payout"`
	AvailableBalance int64                  `json:"available_balance"`
	CurrentPlan      *SubscriptionPlanDTO   `json:"current_plan,omitempty"`
	ActiveSub        *VendorSubscriptionDTO `json:"active_subscription,omitempty"`
}

// VendorTransactionDTO represents one order transaction in finance history.
type VendorTransactionDTO struct {
	OrderID          string    `json:"order_id"`
	OrderNumber      string    `json:"order_number"`
	StoreID          string    `json:"store_id"`
	StoreName        string    `json:"store_name"`
	GrossAmount      int64     `json:"gross_amount"`
	CommissionRate   float64   `json:"commission_rate"`
	CommissionAmount int64     `json:"commission_amount"`
	NetAmount        int64     `json:"net_amount"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
}

// VendorFinanceTransactionsResponse is the paginated transaction list.
type VendorFinanceTransactionsResponse struct {
	Transactions []VendorTransactionDTO `json:"transactions"`
	Pagination   VendorPaginationDTO    `json:"pagination"`
}

// VendorFinancePlansResponse returns available plans, current plan, and upgrade history.
type VendorFinancePlansResponse struct {
	CurrentPlan    *VendorSubscriptionDTO  `json:"current_plan,omitempty"`
	Plans          []SubscriptionPlanDTO   `json:"plans"`
	UpgradeHistory []VendorSubscriptionDTO `json:"upgrade_history"`
}

// PlanUpgradeRequest requests a subscription plan upgrade.
type PlanUpgradeRequest struct {
	PlanID   int16  `json:"plan_id"`
	PlanCode string `json:"plan_code"`
}

// VendorSettlementDTO represents a payout/settlement request.
type VendorSettlementDTO struct {
	ID              string     `json:"id"`
	StoreID         *string    `json:"store_id,omitempty"`
	StoreName       string     `json:"store_name,omitempty"`
	Amount          int64      `json:"amount"`
	Status          string     `json:"status"`
	AccountHolder   string     `json:"account_holder,omitempty"`
	IBAN            string     `json:"iban,omitempty"`
	BankReference   string     `json:"bank_reference,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
	PaidAt          *time.Time `json:"paid_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// VendorFinanceSettlementsResponse is the paginated settlement/payout history.
type VendorFinanceSettlementsResponse struct {
	Settlements []VendorSettlementDTO `json:"settlements"`
	Pagination  VendorPaginationDTO   `json:"pagination"`
}

// CreatePayoutRequest submits a new vendor payout request.
type CreatePayoutRequest struct {
	StoreID       string `json:"store_id"`
	Amount        int64  `json:"amount"`
	AccountHolder string `json:"account_holder"`
	IBAN          string `json:"iban"`
}
