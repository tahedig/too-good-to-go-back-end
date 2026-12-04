package serviceinterface

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
)

// VendorOfferService manages offers owned by the authenticated vendor.
type VendorOfferService interface {
	ListByStore(ctx context.Context, vendorUserID, storeID, status string, page, limit int) (*dto.VendorOfferListResponse, error)
	Create(ctx context.Context, vendorUserID, storeID string, req dto.CreateVendorOfferRequest) (*dto.VendorOfferResponse, error)
	GetByID(ctx context.Context, vendorUserID, offerID string) (*dto.VendorOfferResponse, error)
	Update(ctx context.Context, vendorUserID, offerID string, req dto.UpdateVendorOfferRequest) (*dto.VendorOfferResponse, error)
	Delete(ctx context.Context, vendorUserID, offerID string) error
	Publish(ctx context.Context, vendorUserID, offerID string) (*dto.VendorOfferResponse, error)
	Unpublish(ctx context.Context, vendorUserID, offerID string) (*dto.VendorOfferResponse, error)
}
