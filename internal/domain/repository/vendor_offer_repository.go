package repository

import (
	"context"
	"errors"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

var (
	ErrVendorOfferNotFound    = errors.New("offer not found")
	ErrVendorOfferHasOrders   = errors.New("offer has existing orders")
	ErrVendorStoreNotApproved = errors.New("store is not approved to publish offers")
)

// VendorOfferRepository manages offers owned by the authenticated vendor.
type VendorOfferRepository interface {
	ListByStore(ctx context.Context, vendorUserID, storePublicID string, filter model.VendorOfferFilter) (*model.VendorOfferPage, error)
	Create(ctx context.Context, vendorUserID string, input model.CreateVendorOfferInput) (*model.VendorOffer, error)
	GetByID(ctx context.Context, vendorUserID, offerPublicID string) (*model.VendorOffer, error)
	Update(ctx context.Context, vendorUserID, offerPublicID string, input model.UpdateVendorOfferInput) (*model.VendorOffer, error)
	Delete(ctx context.Context, vendorUserID, offerPublicID string) error
	SetStatus(ctx context.Context, vendorUserID, offerPublicID, status string) (*model.VendorOffer, error)
}
