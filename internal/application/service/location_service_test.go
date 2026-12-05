package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
)

type stubLocationProvider struct {
	revResp    *dto.ReverseGeocodeResponse
	revErr     error
	searchResp []dto.LocationSearchItem
	searchErr  error
}

func (s *stubLocationProvider) ReverseGeocode(_ context.Context, _, _ float64) (*dto.ReverseGeocodeResponse, error) {
	return s.revResp, s.revErr
}

func (s *stubLocationProvider) Search(_ context.Context, _ string, _ int) ([]dto.LocationSearchItem, error) {
	return s.searchResp, s.searchErr
}

func TestLocationServiceReverseGeocodeValidation(t *testing.T) {
	svc := NewLocationService(&stubLocationProvider{})
	ctx := context.Background()

	badCoords := [][2]float64{
		{-90.1, 51.3},
		{90.1, 51.3},
		{35.7, -180.1},
		{35.7, 180.1},
		{math.NaN(), 51.3},
		{35.7, math.Inf(1)},
	}
	for _, c := range badCoords {
		_, err := svc.ReverseGeocode(ctx, c[0], c[1])
		var appErr exception.AppError
		if !errors.As(err, &appErr) || appErr.Code() != exception.CodeBadRequest {
			t.Fatalf("expected BAD_REQUEST for (%v,%v), got %v", c[0], c[1], err)
		}
	}
}

func TestLocationServiceReverseGeocodeNormalization(t *testing.T) {
	svc := NewLocationService(&stubLocationProvider{
		revResp: &dto.ReverseGeocodeResponse{
			City:     "تهران",
			District: "وليعصر",
			Address:  "تهران، خيابان وليعصر",
		},
	})

	res, err := svc.ReverseGeocode(context.Background(), 35.7219, 51.3347)
	if err != nil {
		t.Fatalf("ReverseGeocode failed: %v", err)
	}
	if res.LocationName != "تهران، ولیعصر" || res.District != "ولیعصر" || res.Address != "تهران، خیابان ولیعصر" {
		t.Fatalf("unexpected normalized response: %+v", res)
	}
	if res.Latitude != 35.7219 || res.Longitude != 51.3347 {
		t.Fatalf("unexpected coordinates: %+v", res)
	}
}

func TestLocationServiceSearchValidationAndDeduplication(t *testing.T) {
	svc := NewLocationService(&stubLocationProvider{
		searchResp: []dto.LocationSearchItem{
			{
				ID:        "loc-1",
				City:      "تهران",
				District:  "وليعصر",
				Address:   "تهران، خيابان وليعصر",
				Latitude:  35.72191,
				Longitude: 51.33471,
			},
			{
				// Duplicate by normalized location_name + rounded coords despite different ID and Arabic chars.
				ID:        "loc-2",
				City:      "تهران",
				District:  "ولیعصر",
				Address:   "تهران، خیابان ولیعصر",
				Latitude:  35.72192,
				Longitude: 51.33472,
			},
			{
				// Duplicate ID.
				ID:        "loc-1",
				City:      "تهران",
				District:  "ونک",
				Address:   "تهران، میدان ونک",
				Latitude:  35.7575,
				Longitude: 51.4100,
			},
			{
				ID:        "loc-3",
				City:      "تهران",
				District:  "ونك",
				Address:   "تهران، ميدان ونك",
				Latitude:  35.7575,
				Longitude: 51.4100,
			},
		},
	})
	ctx := context.Background()

	// Empty and oversized queries fail with BAD_REQUEST.
	for _, badQ := range []string{"", "   ", strings.Repeat("آ", 121)} {
		_, err := svc.Search(ctx, badQ, 5)
		var appErr exception.AppError
		if !errors.As(err, &appErr) || appErr.Code() != exception.CodeBadRequest {
			t.Fatalf("expected BAD_REQUEST for query %q, got %v", badQ, err)
		}
	}

	res, err := svc.Search(ctx, "ولیعصر", 10)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("expected 2 deduplicated items, got %d: %+v", len(res.Items), res.Items)
	}
	if res.Items[0].LocationName != "تهران، ولیعصر" || res.Items[1].LocationName != "تهران، ونک" {
		t.Fatalf("unexpected normalized items: %+v", res.Items)
	}
}
