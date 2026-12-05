package geocoding

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
)

const (
	defaultNominatimBaseURL = "https://nominatim.openstreetmap.org"
	nominatimUserAgent      = "too-good-to-go-backend/1.0"
)

type nominatimProvider struct {
	baseURL string
	client  *http.Client
}

// NewNominatimProvider creates a LocationLookupProvider backed by OpenStreetMap Nominatim.
func NewNominatimProvider(baseURL string, timeout time.Duration) serviceinterface.LocationLookupProvider {
	if baseURL == "" {
		baseURL = defaultNominatimBaseURL
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &nominatimProvider{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: timeout},
	}
}

type nominatimAddress struct {
	City          string `json:"city"`
	Town          string `json:"town"`
	Village       string `json:"village"`
	County        string `json:"county"`
	Suburb        string `json:"suburb"`
	Neighbourhood string `json:"neighbourhood"`
	Quarter       string `json:"quarter"`
	CityDistrict  string `json:"city_district"`
	Road          string `json:"road"`
}

type nominatimPlace struct {
	PlaceID     int64            `json:"place_id"`
	DisplayName string           `json:"display_name"`
	Name        string           `json:"name"`
	Lat         string           `json:"lat"`
	Lon         string           `json:"lon"`
	Address     nominatimAddress `json:"address"`
}

func (p *nominatimProvider) ReverseGeocode(ctx context.Context, lat, lng float64) (*dto.ReverseGeocodeResponse, error) {
	u := fmt.Sprintf("%s/reverse?format=jsonv2&lat=%s&lon=%s&addressdetails=1&accept-language=fa",
		p.baseURL,
		strconv.FormatFloat(lat, 'f', 6, 64),
		strconv.FormatFloat(lng, 'f', 6, 64),
	)
	var body nominatimPlace
	if err := p.getJSON(ctx, u, &body); err != nil {
		return nil, err
	}

	city := firstNonEmpty(body.Address.City, body.Address.Town, body.Address.Village, body.Address.County)
	district := firstNonEmpty(body.Address.Neighbourhood, body.Address.Suburb, body.Address.Quarter, body.Address.CityDistrict, body.Address.Road)
	address := NormalizePersianLabel(body.DisplayName)
	return &dto.ReverseGeocodeResponse{
		LocationName: FormatLocationName(city, district, address),
		City:         NormalizePersianLabel(city),
		District:     NormalizePersianLabel(district),
		Address:      address,
		Latitude:     lat,
		Longitude:    lng,
	}, nil
}

func (p *nominatimProvider) Search(ctx context.Context, query string, limit int) ([]dto.LocationSearchItem, error) {
	u := fmt.Sprintf("%s/search?format=jsonv2&q=%s&limit=%d&addressdetails=1&accept-language=fa&countrycodes=ir",
		p.baseURL,
		url.QueryEscape(query),
		limit,
	)
	var body []nominatimPlace
	if err := p.getJSON(ctx, u, &body); err != nil {
		return nil, err
	}

	items := make([]dto.LocationSearchItem, 0, len(body))
	for _, pl := range body {
		lat, errLat := strconv.ParseFloat(pl.Lat, 64)
		lng, errLng := strconv.ParseFloat(pl.Lon, 64)
		if errLat != nil || errLng != nil {
			continue
		}
		city := firstNonEmpty(pl.Address.City, pl.Address.Town, pl.Address.Village, pl.Address.County)
		district := firstNonEmpty(pl.Address.Neighbourhood, pl.Address.Suburb, pl.Address.Quarter, pl.Address.CityDistrict, pl.Name)
		address := NormalizePersianLabel(pl.DisplayName)
		items = append(items, dto.LocationSearchItem{
			ID:           fmt.Sprintf("nominatim-%d", pl.PlaceID),
			LocationName: FormatLocationName(city, district, pl.Name),
			City:         NormalizePersianLabel(city),
			District:     NormalizePersianLabel(district),
			Address:      address,
			Latitude:     lat,
			Longitude:    lng,
		})
	}
	return items, nil
}

func (p *nominatimProvider) getJSON(ctx context.Context, targetURL string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return fmt.Errorf("nominatim build request: %w", err)
	}
	req.Header.Set("User-Agent", nominatimUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("nominatim request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("nominatim returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst); err != nil {
		return fmt.Errorf("nominatim decode response: %w", err)
	}
	return nil
}
