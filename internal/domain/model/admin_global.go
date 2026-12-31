package model

import "time"

type AdminGlobalOrder struct {
	ID            string
	StoreID       string
	VendorID      string
	StoreName     string
	CustomerID    string
	CustomerName  string
	CustomerPhone string
	Quantity      int
	TotalAmount   int64
	Status        string
	CreatedAt     time.Time
}

type AdminCustomer struct {
	ID                      string
	Name                    string
	Phone                   string
	Status                  string
	TotalOrders             int
	TotalSpent              int64
	CreatedAt               time.Time
	RegisteredAt            time.Time
	IsActive                bool
	ActiveReservationsCount int
	ReservationValue        int64
}

type AdminOfferSummary struct {
	Total          int
	Draft          int
	Active         int
	Inactive       int
	SoldOut        int
	Expired        int
	Cancelled      int
	ActiveOffers   int
	AvailablePacks int
	ReservedPacks  int
}

type AdminOrderSummary struct {
	Total              int
	Active             int
	PendingPayment     int
	Paid               int
	Ready              int
	Completed          int
	Cancelled          int
	Expired            int
	NoShow             int
	ActiveReservations int
	ReservedPacks      int
	TotalValue         int64
	DeliveredToday     int
}

type AdminCustomerSummary struct {
	Total     int
	Active    int
	Suspended int
}

type AdminOrderDetail struct {
	ID              string
	Status          string
	OfferID         string
	OfferTitle      string
	Quantity        int
	StoreID         string
	StoreName       string
	VendorID        string
	VendorName      string
	VendorOwnerName string
	Items           []AdminOrderDetailItem
	UnitPrice       int64
	OriginalTotal   int64
	FinalTotal      int64
	PaymentStatus   *string
	DeliveryStatus  string
	CancelDeadline  *time.Time
	CustomerID      string
	CustomerName    string
	CreatedAt       time.Time
}

type AdminOrderDetailItem struct {
	OfferID           string
	Title             string
	Quantity          int
	UnitPrice         int64
	UnitOriginalPrice int64
}

type AdminCustomerProfile struct {
	ID             string
	Name           string
	Phone          string
	AvatarURL      *string
	Status         string
	RegisteredAt   time.Time
	LastLoginAt    *time.Time
	NoShowCount    int
	PenaltyUntil   *time.Time
	OrderCount     int
	CompletedCount int
	CancelledCount int
	TotalSpent     int64
}
