package geocoding

import (
	"math"
	"strings"
)

var labelReplacer = strings.NewReplacer(
	"ي", "ی",
	"ى", "ی",
	"ك", "ک",
	"ة", "ه",
	"ؤ", "و",
	"أ", "ا",
	"إ", "ا",
	"ـ", "",
	"\u200e", "",
	"\u200f", "",
)

var searchKeyReplacer = strings.NewReplacer(
	"ي", "ی",
	"ى", "ی",
	"ك", "ک",
	"ة", "ه",
	"ؤ", "و",
	"أ", "ا",
	"إ", "ا",
	"ـ", "",
	"\u200c", " ",
	"\u200d", "",
	"\u200e", "",
	"\u200f", "",
	"،", " ",
	",", " ",
	"-", " ",
	"_", " ",
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
	"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
	"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
)

// NormalizePersianLabel normalizes Arabic letter variants to standard Persian
// characters and collapses excess whitespace while preserving ZWNJ for display.
func NormalizePersianLabel(s string) string {
	s = labelReplacer.Replace(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}

// NormalizeSearchKey normalizes text for case-insensitive, ZWNJ-insensitive
// Persian search matching and deduplication.
func NormalizeSearchKey(s string) string {
	s = searchKeyReplacer.Replace(strings.TrimSpace(s))
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// FormatLocationName builds a short Persian header label preferring "شهر، محله".
func FormatLocationName(city, district, fallback string) string {
	city = NormalizePersianLabel(city)
	district = NormalizePersianLabel(district)
	fallback = NormalizePersianLabel(fallback)

	switch {
	case city != "" && district != "":
		if NormalizeSearchKey(city) == NormalizeSearchKey(district) {
			return city
		}
		return city + "، " + district
	case city != "":
		return city
	case district != "":
		return district
	default:
		return fallback
	}
}

// HaversineKm returns the great-circle distance in kilometers between two coordinates.
func HaversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusKm = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	lat1Rad := lat1 * math.Pi / 180.0
	lat2Rad := lat2 * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}
