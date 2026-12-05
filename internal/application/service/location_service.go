package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/geocoding"
)

const (
	defaultLocationSearchLimit = 10
	maxLocationSearchLimit     = 20
	maxLocationQueryLength     = 120
)

type locationService struct {
	provider serviceinterface.LocationLookupProvider
}

// NewLocationService creates a LocationService backed by the configured geocoding provider.
func NewLocationService(provider serviceinterface.LocationLookupProvider) serviceinterface.LocationService {
	return &locationService{provider: provider}
}

func (s *locationService) ReverseGeocode(ctx context.Context, lat, lng float64) (*dto.ReverseGeocodeResponse, error) {
	if err := validateCoordinates(lat, lng); err != nil {
		return nil, err
	}

	res, err := s.provider.ReverseGeocode(ctx, lat, lng)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	if res == nil {
		return nil, exception.NewNotFound("location not found")
	}

	city := geocoding.NormalizePersianLabel(res.City)
	district := geocoding.NormalizePersianLabel(res.District)
	address := geocoding.NormalizePersianLabel(res.Address)
	fallback := geocoding.NormalizePersianLabel(res.LocationName)
	if fallback == "" {
		fallback = address
	}

	return &dto.ReverseGeocodeResponse{
		LocationName: geocoding.FormatLocationName(city, district, fallback),
		City:         city,
		District:     district,
		Address:      address,
		Latitude:     lat,
		Longitude:    lng,
	}, nil
}

func (s *locationService) Search(ctx context.Context, query string, limit int) (*dto.LocationSearchResponse, error) {
	trimmed := strings.TrimSpace(query)
	runeCount := utf8.RuneCountInString(trimmed)
	if runeCount == 0 || runeCount > maxLocationQueryLength {
		return nil, exception.NewBadRequest("invalid search query", []exception.FieldError{{
			Field:   "q",
			Message: "q must contain between 1 and 120 characters",
		}})
	}

	if limit <= 0 {
		limit = defaultLocationSearchLimit
	} else if limit > maxLocationSearchLimit {
		limit = maxLocationSearchLimit
	}

	// Request slightly more from the provider so deduplication still yields up to limit items.
	fetchLimit := min(limit*2, maxLocationSearchLimit*2)
	rawItems, err := s.provider.Search(ctx, geocoding.NormalizePersianLabel(trimmed), fetchLimit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}

	items := deduplicateAndNormalizeLocations(rawItems, limit)
	return &dto.LocationSearchResponse{Items: items}, nil
}

func validateCoordinates(lat, lng float64) error {
	var fields []exception.FieldError
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		fields = append(fields, exception.FieldError{
			Field:   "lat",
			Message: "latitude must be between -90 and 90",
		})
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		fields = append(fields, exception.FieldError{
			Field:   "lng",
			Message: "longitude must be between -180 and 180",
		})
	}
	if len(fields) > 0 {
		return exception.NewBadRequest("invalid coordinates", fields)
	}
	return nil
}

func deduplicateAndNormalizeLocations(raw []dto.LocationSearchItem, limit int) []dto.LocationSearchItem {
	items := make([]dto.LocationSearchItem, 0, min(len(raw), limit))
	seenIDs := make(map[string]struct{}, len(raw))
	seenKeys := make(map[string]struct{}, len(raw))

	for _, it := range raw {
		if len(items) >= limit {
			break
		}
		if math.IsNaN(it.Latitude) || math.IsInf(it.Latitude, 0) ||
			math.IsNaN(it.Longitude) || math.IsInf(it.Longitude, 0) {
			continue
		}

		city := geocoding.NormalizePersianLabel(it.City)
		district := geocoding.NormalizePersianLabel(it.District)
		address := geocoding.NormalizePersianLabel(it.Address)
		fallback := geocoding.NormalizePersianLabel(it.LocationName)
		if fallback == "" {
			fallback = address
		}
		locationName := geocoding.FormatLocationName(city, district, fallback)
		if locationName == "" {
			continue
		}

		id := strings.TrimSpace(it.ID)
		if id != "" {
			if _, ok := seenIDs[id]; ok {
				continue
			}
		}

		dedupKey := fmt.Sprintf("%s|%.3f,%.3f", geocoding.NormalizeSearchKey(locationName), it.Latitude, it.Longitude)
		if _, ok := seenKeys[dedupKey]; ok {
			continue
		}

		if id != "" {
			seenIDs[id] = struct{}{}
		}
		seenKeys[dedupKey] = struct{}{}
		items = append(items, dto.LocationSearchItem{
			ID:           id,
			LocationName: locationName,
			City:         city,
			District:     district,
			Address:      address,
			Latitude:     it.Latitude,
			Longitude:    it.Longitude,
		})
	}
	return items
}
