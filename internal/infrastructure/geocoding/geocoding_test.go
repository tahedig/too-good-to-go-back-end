package geocoding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFormatLocationNameAndNormalization(t *testing.T) {
	if got := NormalizePersianLabel("  تهران\u200e،   خيابان وليعصر  "); got != "تهران، خیابان ولیعصر" {
		t.Fatalf("unexpected normalized label: %q", got)
	}
	if got := FormatLocationName("تهران", "وليعصر", "fallback"); got != "تهران، ولیعصر" {
		t.Fatalf("unexpected formatted location_name: %q", got)
	}
	if got := FormatLocationName("تهران", "تهران", "fallback"); got != "تهران" {
		t.Fatalf("expected deduplicated city when city==district, got %q", got)
	}
	if got := FormatLocationName("تهران", "", "fallback"); got != "تهران" {
		t.Fatalf("expected city when district empty, got %q", got)
	}
	if got := FormatLocationName("", "", "خيابان آزادي"); got != "خیابان آزادی" {
		t.Fatalf("expected normalized fallback, got %q", got)
	}
}

func TestLocalProviderReverseGeocodeAndSearch(t *testing.T) {
	p := NewLocalProvider()
	ctx := context.Background()

	rev, err := p.ReverseGeocode(ctx, 35.7219, 51.3347)
	if err != nil {
		t.Fatalf("ReverseGeocode failed: %v", err)
	}
	if rev.LocationName != "تهران، ولیعصر" || rev.City != "تهران" || rev.District != "ولیعصر" {
		t.Fatalf("unexpected reverse result: %+v", rev)
	}
	if rev.Latitude != 35.7219 || rev.Longitude != 51.3347 {
		t.Fatalf("expected requested coordinates preserved, got (%v, %v)", rev.Latitude, rev.Longitude)
	}

	far, err := p.ReverseGeocode(ctx, 48.8566, 2.3522)
	if err != nil {
		t.Fatalf("ReverseGeocode far failed: %v", err)
	}
	if far.LocationName != "موقعیت انتخاب‌شده" {
		t.Fatalf("expected generic fallback outside Iran, got %+v", far)
	}

	// Arabic kaf/yeh + ZWNJ variations should match Persian neighborhoods.
	items, err := p.Search(ctx, "وليعصر", 5)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(items) == 0 || items[0].District != "ولیعصر" {
		t.Fatalf("expected ولیعصر first, got %+v", items)
	}

	zwnjItems, err := p.Search(ctx, "سعادت آباد", 5)
	if err != nil {
		t.Fatalf("Search ZWNJ failed: %v", err)
	}
	if len(zwnjItems) == 0 || zwnjItems[0].ID != "tehran-saadat-abad" {
		t.Fatalf("expected سعادت‌آباد match without ZWNJ, got %+v", zwnjItems)
	}
}

func TestNeshanProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Api-Key") != "test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v5/reverse":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":            "OK",
				"city":              "تهران",
				"neighbourhood":     "وليعصر",
				"formatted_address": "تهران، خيابان وليعصر",
			})
		case "/v1/search":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"title":         "ميدان ونك",
						"address":       "تهران، ميدان ونك",
						"neighbourhood": "ونك",
						"region":        "تهران، استان تهران",
						"location":      map[string]float64{"x": 51.4100, "y": 35.7575},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p := NewNeshanProvider("test-key", srv.URL, 2*time.Second)
	ctx := context.Background()

	rev, err := p.ReverseGeocode(ctx, 35.7219, 51.3347)
	if err != nil {
		t.Fatalf("Neshan ReverseGeocode failed: %v", err)
	}
	if rev.LocationName != "تهران، ولیعصر" || rev.Address != "تهران، خیابان ولیعصر" {
		t.Fatalf("unexpected Neshan reverse result: %+v", rev)
	}

	items, err := p.Search(ctx, "ونک", 5)
	if err != nil {
		t.Fatalf("Neshan Search failed: %v", err)
	}
	if len(items) != 1 || items[0].LocationName != "تهران، ونک" || items[0].Latitude != 35.7575 || items[0].Longitude != 51.4100 {
		t.Fatalf("unexpected Neshan search result: %+v", items)
	}
}

func TestNominatimProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/reverse":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"place_id":     101,
				"display_name": "تهران، خیابان ولیعصر",
				"address": map[string]string{
					"city":          "تهران",
					"neighbourhood": "وليعصر",
				},
			})
		case "/search":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"place_id":     202,
					"display_name": "تهران، تجريش",
					"name":         "تجريش",
					"lat":          "35.8044",
					"lon":          "51.4342",
					"address": map[string]string{
						"city":   "تهران",
						"suburb": "تجريش",
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p := NewNominatimProvider(srv.URL, 2*time.Second)
	ctx := context.Background()

	rev, err := p.ReverseGeocode(ctx, 35.7219, 51.3347)
	if err != nil {
		t.Fatalf("Nominatim ReverseGeocode failed: %v", err)
	}
	if rev.LocationName != "تهران، ولیعصر" {
		t.Fatalf("unexpected Nominatim reverse result: %+v", rev)
	}

	items, err := p.Search(ctx, "تجریش", 5)
	if err != nil {
		t.Fatalf("Nominatim Search failed: %v", err)
	}
	if len(items) != 1 || items[0].ID != "nominatim-202" || items[0].LocationName != "تهران، تجریش" {
		t.Fatalf("unexpected Nominatim search result: %+v", items)
	}
}
