package model

import "time"

// VendorOffer represents a vendor-managed food offer (draft, active, inactive, sold_out, expired, cancelled).
type VendorOffer struct {
	ID                   int64
	PublicID             string
	StoreID              int64
	StorePublicID        string
	OfferType            string
	CategoryID           *int16
	Title                string
	Description          string
	ImageURL             *string
	OriginalPrice        int64
	DiscountPrice        int64
	DiscountPercent      int16
	QuantityTotal        int
	QuantityAvailable    int
	MaxPerUser           int16
	PickupStart          time.Time
	PickupEnd            time.Time
	CancellationDeadline *time.Time
	Allergens            []string
	AllergensDeclared    bool
	Status               string
	PublishedAt          *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// CreateVendorOfferInput carries validated fields to insert a new offer.
type CreateVendorOfferInput struct {
	StorePublicID        string
	OfferType            string
	CategoryID           *int16
	Title                string
	Description          string
	ImageURL             *string
	OriginalPrice        int64
	DiscountPrice        int64
	Quantity             int
	MaxPerUser           int16
	PickupStart          time.Time
	PickupEnd            time.Time
	CancellationDeadline *time.Time
	Allergens            []string
	AllergensDeclared    bool
	Status               string
}

// UpdateVendorOfferInput carries optional fields to update an existing offer.
type UpdateVendorOfferInput struct {
	OfferType            *string
	CategoryID           *int16
	Title                *string
	Description          *string
	ImageURL             *string
	OriginalPrice        *int64
	DiscountPrice        *int64
	QuantityTotal        *int
	MaxPerUser           *int16
	PickupStart          *time.Time
	PickupEnd            *time.Time
	CancellationDeadline *time.Time
	Allergens            *[]string
	AllergensDeclared    *bool
	Status               *string
}

// VendorOfferFilter filters a vendor's store offers list.
type VendorOfferFilter struct {
	Status string
	Page   int
	Limit  int
}

// VendorOfferPage is a paginated list of vendor offers.
type VendorOfferPage struct {
	Offers     []VendorOffer
	TotalItems int
}
