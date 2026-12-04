package dto

import "time"

// ---------- requests (parsed from the query string by the handler) ----------

// CatalogueQuery is the input of GET /offers and GET /stores/{id}/offers.
type CatalogueQuery struct {
	Q                string
	CategoryIDs      []int
	Kind             string
	PriceMin         *int64
	PriceMax         *int64
	PickupFrom       *time.Time
	PickupTo         *time.Time
	PickupTimeFrom   string
	PickupTimeTo     string
	ExcludeAllergens []string
	Lat, Lng         *float64
	RadiusKm         *float64
	Nearby           *bool
	Sort             string
	Cursor           string
	Limit            *int
	UserID           *int64
}

// HomeQuery is the input of the three home sections.
type HomeQuery struct {
	Lat, Lng *float64
	RadiusKm *float64
	Cursor   string
	Limit    *int
	UserID   *int64
}

type MapQuery struct {
	Lat, Lng    *float64
	RadiusKm    *float64
	CategoryIDs []int
	Kind        string
	Limit       *int
	UserID      *int64
}

type FavoritesQuery struct {
	Lat, Lng *float64
	Cursor   string
	Limit    *int
}

// OfferDetailQuery is the input of GET /offers/{id}.
type OfferDetailQuery struct {
	Lat, Lng *float64
	UserID   *int64
}

// ---------- responses ----------

type CatalogueStoreRef struct {
	ID      string  `json:"id" example:"3f2b8f0e-6c1d-4c53-9a43-0d1d5c7a9e11"`
	Name    string  `json:"name" example:"نانوایی صبحگاهی"`
	LogoURL *string `json:"logo_url,omitempty" example:"https://example.com/logo.png"`
}

// CatalogueOfferCard is the one card shape used by every offer list (home, catalogue, favorites).
type CatalogueOfferCard struct {
	ID                string            `json:"id" example:"7d0c2a3e-1f5b-4a52-8c64-2f4e9b1a0c33"`
	Title             string            `json:"title" example:"بسته سورپرایز"`
	ImageURL          *string           `json:"image_url,omitempty"`
	Price             int64             `json:"price" example:"40000"`
	OriginalPrice     int64             `json:"original_price" example:"100000"`
	DiscountPercent   int               `json:"discount_percent" example:"60"`
	Currency          string            `json:"currency" example:"تومان"`
	QuantityAvailable int               `json:"quantity_available" example:"3"`
	AvailabilityBadge string            `json:"availability_badge" example:"۳ بسته موجود"`
	PickupStart       time.Time         `json:"pickup_start"`
	PickupEnd         time.Time         `json:"pickup_end"`
	PickupWindow      string            `json:"pickup_window" example:"امروز، ۱۸:۰۰-۱۹:۰۰"`
	CategorySlug      string            `json:"category_slug,omitempty" example:"bakery"`
	CategoryName      string            `json:"category_name,omitempty" example:"نانوایی"`
	DistanceM         *int64            `json:"distance_m,omitempty" example:"600"`
	DistanceText      string            `json:"distance_text,omitempty" example:"۰.۶ کیلومتر"`
	Store             CatalogueStoreRef `json:"store"`
	IsFavorite        bool              `json:"is_favorite" example:"false"`
}

// CatalogueOfferList is a keyset-paginated list. Send next_cursor back as ?cursor= to get the next page.
type CatalogueOfferList struct {
	Items      []CatalogueOfferCard `json:"items"`
	TotalCount *int64               `json:"total_count,omitempty" example:"22"`
	HasMore    bool                 `json:"has_more" example:"true"`
	NextCursor *string              `json:"next_cursor,omitempty" example:"eyJzIjoibmVhcmVzdCIsImsxIjo2MDB9"`
}

type HomeCategoryResponse struct {
	ID   int    `json:"id" example:"1"`
	Slug string `json:"slug" example:"bakery"`
	Name string `json:"name" example:"نانوایی"`
	Kind string `json:"kind" example:"bakery"`
}

type HomeCategoriesResponse struct {
	Items []HomeCategoryResponse `json:"items"`
}

type FilterOption struct {
	Value string `json:"value" example:"price_asc"`
	Label string `json:"label" example:"ارزان‌ترین"`
}

type FilterPriceRange struct {
	Min int64 `json:"min" example:"40000"`
	Max int64 `json:"max" example:"70000"`
}

type FilterPickupTimeConfig struct {
	Min         string `json:"min" example:"08:00"`
	Max         string `json:"max" example:"23:00"`
	StepMinutes int    `json:"step_minutes" example:"30"`
}

type FilterPickupDayRange struct {
	MinDaysAhead int `json:"min_days_ahead" example:"0"`
	MaxDaysAhead int `json:"max_days_ahead" example:"2"`
}

type CatalogueFiltersResponse struct {
	Kinds          []FilterOption         `json:"kinds"`
	Categories     []HomeCategoryResponse `json:"categories"`
	Allergens      []FilterOption         `json:"allergens"`
	Price          FilterPriceRange       `json:"price"`
	SortOptions    []FilterOption         `json:"sort_options"`
	OfferCount     int64                  `json:"offer_count" example:"22"`
	NearbyRadiusKm float64                `json:"nearby_radius_km" example:"5"`
	PickupTime     FilterPickupTimeConfig `json:"pickup_time"`
	PickupDayRange FilterPickupDayRange   `json:"pickup_day_range"`
	Timezone       string                 `json:"timezone" example:"Asia/Tehran"`
}

type CatalogueMapOffer struct {
	ID                string                `json:"id"`
	Title             string                `json:"title"`
	ImageURL          *string               `json:"image_url,omitempty"`
	Price             int64                 `json:"price"`
	OriginalPrice     int64                 `json:"original_price"`
	DiscountPercent   int                   `json:"discount_percent"`
	Currency          string                `json:"currency"`
	QuantityAvailable int                   `json:"quantity_available"`
	PickupWindow      string                `json:"pickup_window"`
	CategorySlug      string                `json:"category_slug,omitempty"`
	DistanceM         *int64                `json:"distance_m,omitempty"`
	DistanceText      string                `json:"distance_text,omitempty"`
	Store             CatalogueStoreRef     `json:"store"`
	Location          StoreLocationResponse `json:"location"`
	IsFavorite        bool                  `json:"is_favorite"`
}

type CatalogueMapResponse struct {
	Center   StoreLocationResponse `json:"center"`
	RadiusKm float64               `json:"radius_km" example:"5"`
	Items    []CatalogueMapOffer   `json:"items"` // group by store.id on the client for one pin per store
}

type FavoriteOfferResponse struct {
	OfferID    string `json:"offer_id"`
	IsFavorite bool   `json:"is_favorite" example:"true"`
}

// OfferDetailStore is the store block shown on the customer product details page.
type OfferDetailStore struct {
	ID                 string                `json:"id" example:"3f2b8f0e-6c1d-4c53-9a43-0d1d5c7a9e11"`
	Name               string                `json:"name" example:"نان صبحگاهی"`
	LogoURL            *string               `json:"logo_url,omitempty" example:"https://example.com/logo.png"`
	City               string                `json:"city,omitempty" example:"تهران"`
	District           *string               `json:"district,omitempty" example:"ولیعصر"`
	Address            string                `json:"address" example:"تهران، خیابان ولیعصر، پلاک ۱۲"`
	PickupInstructions string                `json:"pickup_instructions,omitempty" example:"در بازه تعیین‌شده از پیشخوان تحویل بگیرید."`
	Location           StoreLocationResponse `json:"location"`
}

// OfferDetailResponse is the full payload for GET /offers/{id} (TEAM-47).
type OfferDetailResponse struct {
	ID                   string           `json:"id" example:"7d0c2a3e-1f5b-4a52-8c64-2f4e9b1a0c33"`
	Title                string           `json:"title" example:"بسته غافلگیری نانوایی"`
	Description          string           `json:"description" example:"ترکیبی از نان‌ها و شیرینی‌های باقی‌مانده پخت امروز."`
	ImageURL             *string          `json:"image_url,omitempty"`
	Price                int64            `json:"price" example:"40000"`
	OriginalPrice        int64            `json:"original_price" example:"115000"`
	DiscountPercent      int              `json:"discount_percent" example:"65"`
	Currency             string           `json:"currency" example:"تومان"`
	QuantityAvailable    int              `json:"quantity_available" example:"3"`
	AvailabilityBadge    string           `json:"availability_badge" example:"۳ بسته موجود"`
	PickupStart          time.Time        `json:"pickup_start"`
	PickupEnd            time.Time        `json:"pickup_end"`
	PickupWindow         string           `json:"pickup_window" example:"امروز، ۱۸:۰۰-۱۹:۰۰"`
	CancellationDeadline time.Time        `json:"cancellation_deadline"`
	CategorySlug         string           `json:"category_slug,omitempty" example:"bakery"`
	CategoryName         string           `json:"category_name,omitempty" example:"نانوایی"`
	Allergens            []FilterOption   `json:"allergens"`
	AllergensDeclared    bool             `json:"allergens_declared" example:"false"`
	DistanceM            *int64           `json:"distance_m,omitempty" example:"600"`
	DistanceText         string           `json:"distance_text,omitempty" example:"۰.۶ کیلومتر"`
	Store                OfferDetailStore `json:"store"`
	IsFavorite           bool             `json:"is_favorite" example:"false"`
}
