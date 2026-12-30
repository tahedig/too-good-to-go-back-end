package model

import "time"

type AdminAudit struct {
	AdminPublicID string
	Action        string
	EntityType    string
	EntityID      string
	Details       map[string]any
	IP            string
	UserAgent     string
	RequestID     string
}

type AdminPlan struct {
	ID              int16     `json:"id"`
	Code            string    `json:"code"`
	NameFa          string    `json:"name_fa"`
	Description     *string   `json:"description,omitempty"`
	MonthlyPrice    int64     `json:"monthly_price"`
	CommissionRate  float64   `json:"commission_rate"`
	MaxStores       int16     `json:"max_stores"`
	MaxActiveOffers int16     `json:"max_active_offers"`
	DurationDays    int16     `json:"duration_days"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type AdminPlanUpdate struct {
	Code            *string
	NameFa          *string
	Description     *string
	MonthlyPrice    *int64
	CommissionRate  *float64
	MaxStores       *int16
	MaxActiveOffers *int16
	DurationDays    *int16
	IsActive        *bool
}

type AdminSubscription struct {
	ID         string     `json:"id"`
	VendorName string     `json:"vendor_name"`
	PlanCode   string     `json:"plan_code"`
	PlanName   string     `json:"plan_name"`
	Status     string     `json:"status"`
	PricePaid  int64      `json:"price_paid"`
	StartsAt   *time.Time `json:"starts_at,omitempty"`
	EndsAt     *time.Time `json:"ends_at,omitempty"`
	ReviewNote *string    `json:"review_note,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type AdminTransaction struct {
	ID               string    `json:"id"`
	Type             string    `json:"type"`
	Amount           int64     `json:"amount"`
	Reference        string    `json:"reference"`
	CustomerName     string    `json:"customer_name"`
	StoreName        string    `json:"store_name"`
	Status           string    `json:"status"`
	ItemsTotal       int64     `json:"items_total"`
	ServiceFee       int64     `json:"service_fee"`
	TotalAmount      int64     `json:"total_amount"`
	CommissionAmount int64     `json:"commission_amount"`
	VendorPayout     int64     `json:"vendor_payout"`
	CompletedAt      time.Time `json:"completed_at"`
}

type AdminSettlement struct {
	ID              string     `json:"id"`
	VendorName      string     `json:"vendor_name"`
	StoreName       *string    `json:"store_name,omitempty"`
	Amount          int64      `json:"amount"`
	Status          string     `json:"status"`
	IBAN            *string    `json:"iban,omitempty"`
	BankReference   *string    `json:"bank_reference,omitempty"`
	RejectionReason *string    `json:"rejection_reason,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	PaidAt          *time.Time `json:"paid_at,omitempty"`
}

type AdminFinanceOverview struct {
	GrossRevenue           int64               `json:"gross_revenue"`
	PlatformCommission     int64               `json:"platform_commission"`
	VendorPayouts          int64               `json:"vendor_payouts"`
	PendingSettlements     int64               `json:"pending_settlements"`
	PendingSettlementCount int64               `json:"pending_settlement_count"`
	CompletedOrders        int64               `json:"completed_orders"`
	ActiveSubscriptions    int64               `json:"active_subscriptions"`
	Period                 string              `json:"period"`
	PeriodStart            time.Time           `json:"period_start"`
	PeriodEnd              time.Time           `json:"period_end"`
	DailyRevenue           []AdminFinanceDaily `json:"daily_revenue"`
}

type AdminCommission struct {
	DefaultRate float64             `json:"default_percent"`
	Categories  []AdminCategoryRate `json:"category_overrides"`
}

type AdminCommissionOverride struct {
	CategoryID int16
	Percent    *float64
}

type AdminCategoryRate struct {
	CategoryID int16     `json:"category_id"`
	Name       string    `json:"category_name"`
	Rate       float64   `json:"percent"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type AdminTicketSummary struct {
	Open       int `json:"open"`
	InProgress int `json:"in_progress"`
	Resolved   int `json:"resolved"`
}

type AdminTicket struct {
	ID        string               `json:"id"`
	UserName  string               `json:"user_name"`
	Subject   string               `json:"subject"`
	Body      string               `json:"body"`
	Status    string               `json:"status"`
	CreatedAt time.Time            `json:"created_at"`
	UpdatedAt time.Time            `json:"updated_at"`
	Messages  []AdminTicketMessage `json:"messages,omitempty"`
}

type AdminTicketMessage struct {
	AuthorName string    `json:"author_name"`
	AuthorType string    `json:"author_type"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

type AdminSetting struct {
	Key         string    `json:"key"`
	Value       any       `json:"value"`
	Description *string   `json:"description,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type AdminSettings struct {
	SupportPhone      string    `json:"support_phone"`
	CancelWindowHours int       `json:"cancel_window_hours"`
	MaintenanceMode   bool      `json:"maintenance_mode"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type AdminActivity struct {
	ID            string         `json:"id"`
	AdminPublicID string         `json:"admin_public_id"`
	AdminName     string         `json:"admin_name"`
	Action        string         `json:"action"`
	EntityType    string         `json:"entity_type"`
	EntityID      string         `json:"entity_id"`
	Details       map[string]any `json:"details"`
	IP            *string        `json:"ip,omitempty"`
	RequestID     *string        `json:"request_id,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

type AdminFinanceDaily struct {
	Date       string `json:"date"`
	GrossSales int64  `json:"gross_sales"`
	Commission int64  `json:"commission"`
}

type AdminFinanceReport struct {
	Period             string              `json:"period"`
	PeriodStart        time.Time           `json:"period_start"`
	PeriodEnd          time.Time           `json:"period_end"`
	GrossSales         int64               `json:"gross_sales"`
	PlatformCommission int64               `json:"platform_commission"`
	Refunds            int64               `json:"refunds"`
	PayoutsPaid        int64               `json:"payouts_paid"`
	PayoutsPending     int64               `json:"payouts_pending"`
	DailyRevenue       []AdminFinanceDaily `json:"daily_revenue"`
}
