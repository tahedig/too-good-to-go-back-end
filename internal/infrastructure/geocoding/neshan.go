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
	defaultNeshanBaseURL = "https://api.neshan.org"
	defaultSearchBiasLat = 35.6892
	defaultSearchBiasLng = 51.3890
)

type neshanProvider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

// NewNeshanProvider creates a LocationLookupProvider backed by Neshan Maps API.
func NewNeshanProvider(apiKey, baseURL string, timeout time.Duration) serviceinterface.LocationLookupProvider {
	if baseURL == "" {
		baseURL = defaultNeshanBaseURL
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &neshanProvider{
		apiKey:  apiKey,
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: timeout},
	}
}

type neshanReverseResp struct {
	Status           string `json:"status"`
	FormattedAddress string `json:"formatted_address"`
	City             string `json:"city"`
	County           string `json:"county"`
	District         string `json:"district"`
	Neighbourhood    string `json:"neighbourhood"`
	RouteName        string `json:"route_name"`
}

func (p *neshanProvider) ReverseGeocode(ctx context.Context, lat, lng float64) (*dto.ReverseGeocodeResponse, error) {
	u := fmt.Sprintf("%s/v5/reverse?lat=%s&lng=%s",
		p.baseURL,
		strconv.FormatFloat(lat, 'f', 6, 64),
		strconv.FormatFloat(lng, 'f', 6, 64),
	)
	var body neshanReverseResp
	if err := p.getJSON(ctx, u, &body); err != nil {
		return nil, err
	}

	city := firstNonEmpty(body.City, body.County)
	district := firstNonEmpty(body.Neighbourhood, body.District, body.RouteName)
	address := NormalizePersianLabel(body.FormattedAddress)
	return &dto.ReverseGeocodeResponse{
		LocationName: FormatLocationName(city, district, address),
		City:         NormalizePersianLabel(city),
		District:     NormalizePersianLabel(district),
		Address:      address,
		Latitude:     lat,
		Longitude:    lng,
	}, nil
}

type neshanSearchResp struct {
	Items []struct {
		Title         string `json:"title"`
		Address       string `json:"address"`
		Neighbourhood string `json:"neighbourhood"`
		Region        string `json:"region"`
		Location      struct {
			X float64 `json:"x"` // longitude
			Y float64 `json:"y"` // latitude
		} `json:"location"`
	} `json:"items"`
}

func (p *neshanProvider) Search(ctx context.Context, query string, limit int) ([]dto.LocationSearchItem, error) {
	u := fmt.Sprintf("%s/v1/search?term=%s&lat=%s&lng=%s",
		p.baseURL,
		url.QueryEscape(query),
		strconv.FormatFloat(defaultSearchBiasLat, 'f', 4, 64),
		strconv.FormatFloat(defaultSearchBiasLng, 'f', 4, 64),
	)
	var body neshanSearchResp
	if err := p.getJSON(ctx, u, &body); err != nil {
		return nil, err
	}

	items := make([]dto.LocationSearchItem, 0, min(len(body.Items), limit))
	for i, it := range body.Items {
		if len(items) >= limit {
			break
		}
		city := extractCityFromRegion(it.Region)
		district := firstNonEmpty(it.Neighbourhood, it.Title)
		address := NormalizePersianLabel(it.Address)
		if address == "" {
			address = NormalizePersianLabel(it.Title)
		}
		items = append(items, dto.LocationSearchItem{
			ID:           fmt.Sprintf("neshan-%d-%.4f-%.4f", i, it.Location.Y, it.Location.X),
			LocationName: FormatLocationName(city, district, it.Title),
			City:         NormalizePersianLabel(city),
			District:     NormalizePersianLabel(district),
			Address:      address,
			Latitude:     it.Location.Y,
			Longitude:    it.Location.X,
		})
	}
	return items, nil
}

func (p *neshanProvider) getJSON(ctx context.Context, targetURL string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return fmt.Errorf("neshan build request: %w", err)
	}
	req.Header.Set("Api-Key", p.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("neshan request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("neshan returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst); err != nil {
		return fmt.Errorf("neshan decode response: %w", err)
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func extractCityFromRegion(region string) string {
	region = NormalizePersianLabel(region)
	if region == "" {
		return ""
	}
	parts := strings.Split(region, "،")
	if len(parts) > 0 {
		return strings.TrimSpace(parts[0])
	}
	return region
}
