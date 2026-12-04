package dto

import "time"

// VendorOfferResponse represents a vendor-owned offer (including draft, inactive, ended).
type VendorOfferResponse struct {
	ID                   string     `json:"id"`
	StoreID              string     `json:"store_id"`
	OfferType            string     `json:"offer_type"`
	CategoryID           *int16     `json:"category_id,omitempty"`
	Title                string     `json:"title"`
	Description          string     `json:"description"`
	ImageURL             *string    `json:"image_url,omitempty"`
	Images               []string   `json:"images,omitempty"`
	OriginalPrice        int64      `json:"original_price"`
	DiscountPrice        int64      `json:"discount_price"`
	DiscountPercent      int16      `json:"discount_percent"`
	QuantityTotal        int        `json:"quantity_total"`
	QuantityAvailable    int        `json:"quantity_available"`
	MaxPerUser           int16      `json:"max_per_user"`
	PickupStart          time.Time  `json:"pickup_start"`
	PickupEnd            time.Time  `json:"pickup_end"`
	CancellationDeadline *time.Time `json:"cancellation_deadline,omitempty"`
	Allergens            []string   `json:"allergens"`
	AllergensDeclared    bool       `json:"allergens_declared"`
	Status               string     `json:"status"`
	PublishedAt          *time.Time `json:"published_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// VendorOfferListResponse is the paginated list of a store's offers for its vendor.
type VendorOfferListResponse struct {
	Offers     []VendorOfferResponse `json:"offers"`
	Pagination VendorPaginationDTO   `json:"pagination"`
}

// CreateVendorOfferRequest creates a new offer under a vendor's store.
type CreateVendorOfferRequest struct {
	OfferType            string     `json:"offer_type"`
	CategoryID           *int16     `json:"category_id"`
	Title                string     `json:"title"`
	Description          string     `json:"description"`
	ImageURL             *string    `json:"image_url"`
	Images               []string   `json:"images"`
	OriginalPrice        int64      `json:"original_price"`
	DiscountPrice        int64      `json:"discount_price"`
	Quantity             int        `json:"quantity"`
	MaxPerUser           *int16     `json:"max_per_user"`
	PickupStart          *time.Time `json:"pickup_start"`
	PickupEnd            *time.Time `json:"pickup_end"`
	PickupDate           string     `json:"pickup_date"`
	PickupStartTime      string     `json:"pickup_start_time"`
	PickupEndTime        string     `json:"pickup_end_time"`
	CancellationDeadline *time.Time `json:"cancellation_deadline"`
	Allergens            []string   `json:"allergens"`
	AllergensDeclared    *bool      `json:"allergens_declared"`
	Status               string     `json:"status"`
}

// UpdateVendorOfferRequest partially updates a vendor's offer.
type UpdateVendorOfferRequest struct {
	OfferType            *string    `json:"offer_type"`
	CategoryID           *int16     `json:"category_id"`
	Title                *string    `json:"title"`
	Description          *string    `json:"description"`
	ImageURL             *string    `json:"image_url"`
	Images               []string   `json:"images"`
	OriginalPrice        *int64     `json:"original_price"`
	DiscountPrice        *int64     `json:"discount_price"`
	Quantity             *int       `json:"quantity"`
	MaxPerUser           *int16     `json:"max_per_user"`
	PickupStart          *time.Time `json:"pickup_start"`
	PickupEnd            *time.Time `json:"pickup_end"`
	PickupDate           *string    `json:"pickup_date"`
	PickupStartTime      *string    `json:"pickup_start_time"`
	PickupEndTime        *string    `json:"pickup_end_time"`
	CancellationDeadline *time.Time `json:"cancellation_deadline"`
	Allergens            *[]string  `json:"allergens"`
	AllergensDeclared    *bool      `json:"allergens_declared"`
	Status               *string    `json:"status"`
}
