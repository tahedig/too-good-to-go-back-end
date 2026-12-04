package memory

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

// VendorOfferRepository is an in-memory VendorOfferRepository for tests and DATABASE_URL-less dev.
type VendorOfferRepository struct {
	mu           sync.Mutex
	nextID       int64
	offers       map[string]*model.VendorOffer // key: offer PublicID
	owners       map[string]string             // offer PublicID -> vendorUserID
	storeOwners  map[string]string             // store PublicID -> vendorUserID
	storeApprove map[string]bool               // store PublicID -> approved
	hasOrders    map[string]bool               // offer PublicID -> has orders
}

func NewVendorOfferRepository() *VendorOfferRepository {
	return &VendorOfferRepository{
		nextID:       1,
		offers:       make(map[string]*model.VendorOffer),
		owners:       make(map[string]string),
		storeOwners:  make(map[string]string),
		storeApprove: make(map[string]bool),
		hasOrders:    make(map[string]bool),
	}
}

var _ repository.VendorOfferRepository = (*VendorOfferRepository)(nil)

// SeedStore registers a store for a vendor in memory tests.
func (r *VendorOfferRepository) SeedStore(vendorUserID, storePublicID string, approved bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.storeOwners[storePublicID] = vendorUserID
	r.storeApprove[storePublicID] = approved
}

// MarkHasOrders marks an offer as having existing reservations.
func (r *VendorOfferRepository) MarkHasOrders(offerPublicID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hasOrders[offerPublicID] = true
}

func (r *VendorOfferRepository) ListByStore(_ context.Context, vendorUserID, storePublicID string, filter model.VendorOfferFilter) (*model.VendorOfferPage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if owner, ok := r.storeOwners[storePublicID]; !ok || owner != vendorUserID {
		return nil, repository.ErrStoreNotFound
	}
	var matched []model.VendorOffer
	for _, o := range r.offers {
		if o.StorePublicID != storePublicID {
			continue
		}
		if filter.Status != "" && o.Status != filter.Status {
			continue
		}
		matched = append(matched, *o)
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 {
		limit = 20
	}
	total := len(matched)
	start := (page - 1) * limit
	if start >= total {
		return &model.VendorOfferPage{Offers: []model.VendorOffer{}, TotalItems: total}, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	return &model.VendorOfferPage{Offers: matched[start:end], TotalItems: total}, nil
}

func (r *VendorOfferRepository) Create(_ context.Context, vendorUserID string, input model.CreateVendorOfferInput) (*model.VendorOffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	owner, ok := r.storeOwners[input.StorePublicID]
	if !ok || owner != vendorUserID {
		return nil, repository.ErrStoreNotFound
	}
	if input.Status == "active" && !r.storeApprove[input.StorePublicID] {
		return nil, repository.ErrVendorStoreNotApproved
	}
	id := r.nextID
	r.nextID++
	pubID := fmt.Sprintf("00000000-0000-0000-0000-%012d", id)
	now := time.Now().UTC()
	var pubAt *time.Time
	if input.Status == "active" {
		pubAt = &now
	}
	pct := int16(math.Round((1.0 - float64(input.DiscountPrice)/float64(input.OriginalPrice)) * 100))
	allergens := append([]string(nil), input.Allergens...)
	o := &model.VendorOffer{
		ID:                   id,
		PublicID:             pubID,
		StoreID:              id,
		StorePublicID:        input.StorePublicID,
		OfferType:            input.OfferType,
		CategoryID:           input.CategoryID,
		Title:                input.Title,
		Description:          input.Description,
		ImageURL:             input.ImageURL,
		OriginalPrice:        input.OriginalPrice,
		DiscountPrice:        input.DiscountPrice,
		DiscountPercent:      pct,
		QuantityTotal:        input.Quantity,
		QuantityAvailable:    input.Quantity,
		MaxPerUser:           input.MaxPerUser,
		PickupStart:          input.PickupStart,
		PickupEnd:            input.PickupEnd,
		CancellationDeadline: input.CancellationDeadline,
		Allergens:            allergens,
		AllergensDeclared:    input.AllergensDeclared,
		Status:               input.Status,
		PublishedAt:          pubAt,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	r.offers[pubID] = o
	r.owners[pubID] = vendorUserID
	cp := *o
	return &cp, nil
}

func (r *VendorOfferRepository) GetByID(_ context.Context, vendorUserID, offerPublicID string) (*model.VendorOffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.offers[offerPublicID]
	if !ok || r.owners[offerPublicID] != vendorUserID {
		return nil, repository.ErrVendorOfferNotFound
	}
	cp := *o
	return &cp, nil
}

func (r *VendorOfferRepository) Update(_ context.Context, vendorUserID, offerPublicID string, input model.UpdateVendorOfferInput) (*model.VendorOffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.offers[offerPublicID]
	if !ok || r.owners[offerPublicID] != vendorUserID {
		return nil, repository.ErrVendorOfferNotFound
	}
	if input.OfferType != nil {
		o.OfferType = *input.OfferType
	}
	if input.CategoryID != nil {
		o.CategoryID = input.CategoryID
	}
	if input.Title != nil {
		o.Title = *input.Title
	}
	if input.Description != nil {
		o.Description = *input.Description
	}
	if input.ImageURL != nil {
		o.ImageURL = input.ImageURL
	}
	if input.OriginalPrice != nil {
		o.OriginalPrice = *input.OriginalPrice
	}
	if input.DiscountPrice != nil {
		o.DiscountPrice = *input.DiscountPrice
	}
	if input.QuantityTotal != nil {
		delta := *input.QuantityTotal - o.QuantityTotal
		o.QuantityTotal = *input.QuantityTotal
		o.QuantityAvailable += delta
		if o.QuantityAvailable < 0 {
			o.QuantityAvailable = 0
		}
		if o.QuantityAvailable > o.QuantityTotal {
			o.QuantityAvailable = o.QuantityTotal
		}
	}
	if input.MaxPerUser != nil {
		o.MaxPerUser = *input.MaxPerUser
	}
	if input.PickupStart != nil {
		o.PickupStart = *input.PickupStart
	}
	if input.PickupEnd != nil {
		o.PickupEnd = *input.PickupEnd
	}
	if input.CancellationDeadline != nil {
		o.CancellationDeadline = input.CancellationDeadline
	}
	if input.Allergens != nil {
		o.Allergens = append([]string(nil), (*input.Allergens)...)
	}
	if input.AllergensDeclared != nil {
		o.AllergensDeclared = *input.AllergensDeclared
	}
	if input.Status != nil {
		o.Status = *input.Status
	}
	o.DiscountPercent = int16(math.Round((1.0 - float64(o.DiscountPrice)/float64(o.OriginalPrice)) * 100))
	o.UpdatedAt = time.Now().UTC()
	cp := *o
	return &cp, nil
}

func (r *VendorOfferRepository) Delete(_ context.Context, vendorUserID, offerPublicID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.offers[offerPublicID]; !ok || r.owners[offerPublicID] != vendorUserID {
		return repository.ErrVendorOfferNotFound
	}
	if r.hasOrders[offerPublicID] {
		return repository.ErrVendorOfferHasOrders
	}
	delete(r.offers, offerPublicID)
	delete(r.owners, offerPublicID)
	return nil
}

func (r *VendorOfferRepository) SetStatus(_ context.Context, vendorUserID, offerPublicID, status string) (*model.VendorOffer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.offers[offerPublicID]
	if !ok || r.owners[offerPublicID] != vendorUserID {
		return nil, repository.ErrVendorOfferNotFound
	}
	if status == "active" && !r.storeApprove[o.StorePublicID] {
		return nil, repository.ErrVendorStoreNotApproved
	}
	o.Status = status
	if status == "active" && o.PublishedAt == nil {
		now := time.Now().UTC()
		o.PublishedAt = &now
	}
	o.UpdatedAt = time.Now().UTC()
	cp := *o
	return &cp, nil
}
