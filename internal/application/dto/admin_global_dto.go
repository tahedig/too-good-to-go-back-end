package dto

import "time"

type AdminGlobalOfferSummaryResponse struct {
	Total          int `json:"total"`
	Draft          int `json:"draft"`
	Active         int `json:"active"`
	Inactive       int `json:"inactive"`
	SoldOut        int `json:"sold_out"`
	Expired        int `json:"expired"`
	Cancelled      int `json:"cancelled"`
	ActiveOffers   int `json:"active_offers"`
	AvailablePacks int `json:"available_packs"`
	ReservedPacks  int `json:"reserved_packs"`
}

type AdminGlobalOfferListResponse struct {
	Items   []AdminOfferResponse            `json:"items"`
	Total   int                             `json:"total"`
	Page    int                             `json:"page"`
	Limit   int                             `json:"limit"`
	Summary AdminGlobalOfferSummaryResponse `json:"summary"`
}

type AdminGlobalOrderResponse struct {
	ID           string    `json:"id"`
	StoreID      string    `json:"store_id"`
	StoreName    string    `json:"store_name"`
	CustomerID   string    `json:"customer_id"`
	CustomerName string    `json:"customer_name"`
	Quantity     int       `json:"quantity"`
	TotalAmount  int64     `json:"total_amount"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type AdminGlobalOrderSummaryResponse struct {
	Total              int   `json:"total"`
	Active             int   `json:"active"`
	PendingPayment     int   `json:"pending_payment"`
	Paid               int   `json:"paid"`
	Ready              int   `json:"ready"`
	Completed          int   `json:"completed"`
	Cancelled          int   `json:"cancelled"`
	Expired            int   `json:"expired"`
	NoShow             int   `json:"no_show"`
	ActiveReservations int   `json:"active_reservations"`
	ReservedPacks      int   `json:"reserved_packs"`
	TotalValue         int64 `json:"total_value"`
	DeliveredToday     int   `json:"delivered_today"`
}

type AdminGlobalOrderListResponse struct {
	Items   []AdminGlobalOrderResponse      `json:"items"`
	Total   int                             `json:"total"`
	Page    int                             `json:"page"`
	Limit   int                             `json:"limit"`
	Summary AdminGlobalOrderSummaryResponse `json:"summary"`
}

type AdminCustomerResponse struct {
	ID                      string    `json:"id"`
	Name                    string    `json:"name"`
	Phone                   string    `json:"phone"`
	Status                  string    `json:"status"`
	RegisteredAt            time.Time `json:"registered_at"`
	IsActive                bool      `json:"is_active"`
	ActiveReservationsCount int       `json:"active_reservations_count"`
	ReservationValue        int64     `json:"reservation_value"`
	TotalOrders             int       `json:"total_orders"`
	TotalSpent              int64     `json:"total_spent"`
	CreatedAt               time.Time `json:"created_at"`
}

type AdminCustomerSummaryResponse struct {
	Total     int `json:"total"`
	Active    int `json:"active"`
	Suspended int `json:"suspended"`
}

type AdminCustomerListResponse struct {
	Items   []AdminCustomerResponse      `json:"items"`
	Total   int                          `json:"total"`
	Page    int                          `json:"page"`
	Limit   int                          `json:"limit"`
	Summary AdminCustomerSummaryResponse `json:"summary"`
}

type AdminOrderDetailResponse struct {
	ID              string                         `json:"id"`
	Status          string                         `json:"status"`
	OfferID         string                         `json:"offer_id"`
	OfferTitle      string                         `json:"offer_title"`
	Quantity        int                            `json:"quantity"`
	StoreID         string                         `json:"store_id"`
	StoreName       string                         `json:"store_name"`
	VendorID        string                         `json:"vendor_id"`
	VendorName      string                         `json:"vendor_name"`
	VendorOwnerName string                         `json:"vendor_owner_name"`
	Items           []AdminOrderDetailItemResponse `json:"items"`
	UnitPrice       int64                          `json:"unit_price"`
	OriginalTotal   int64                          `json:"original_total"`
	FinalTotal      int64                          `json:"final_total"`
	PaymentStatus   *string                        `json:"payment_status"`
	DeliveryStatus  string                         `json:"delivery_status"`
	CancelDeadline  *time.Time                     `json:"cancel_deadline"`
	CustomerID      string                         `json:"customer_id"`
	CustomerName    string                         `json:"customer_name"`
	CreatedAt       time.Time                      `json:"created_at"`
}

type AdminOrderDetailItemResponse struct {
	OfferID           string `json:"offer_id"`
	Title             string `json:"title"`
	Quantity          int    `json:"quantity"`
	UnitPrice         int64  `json:"unit_price"`
	UnitOriginalPrice int64  `json:"unit_original_price"`
}

type AdminCustomerProfileResponse struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Phone          string     `json:"phone"`
	AvatarURL      *string    `json:"avatar_url,omitempty"`
	Status         string     `json:"status"`
	RegisteredAt   time.Time  `json:"registered_at"`
	LastLoginAt    *time.Time `json:"last_login_at,omitempty"`
	NoShowCount    int        `json:"no_show_count"`
	PenaltyUntil   *time.Time `json:"penalty_until,omitempty"`
	OrderCount     int        `json:"order_count"`
	CompletedCount int        `json:"completed_count"`
	CancelledCount int        `json:"cancelled_count"`
	TotalSpent     int64      `json:"total_spent"`
}
