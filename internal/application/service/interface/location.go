package serviceinterface

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
)

// LocationLookupProvider resolves coordinates and Persian location queries.
// Implementations live in internal/infrastructure/geocoding.
type LocationLookupProvider interface {
	ReverseGeocode(ctx context.Context, lat, lng float64) (*dto.ReverseGeocodeResponse, error)
	Search(ctx context.Context, query string, limit int) ([]dto.LocationSearchItem, error)
}

// LocationService validates and normalizes public location lookup responses.
type LocationService interface {
	ReverseGeocode(ctx context.Context, lat, lng float64) (*dto.ReverseGeocodeResponse, error)
	Search(ctx context.Context, query string, limit int) (*dto.LocationSearchResponse, error)
}
