package dto

// ReverseGeocodeResponse is the resolved Persian address and header-friendly label
// for a latitude/longitude pair.
type ReverseGeocodeResponse struct {
	LocationName string  `json:"location_name" example:"تهران، ولیعصر"`
	City         string  `json:"city" example:"تهران"`
	District     string  `json:"district" example:"ولیعصر"`
	Address      string  `json:"address" example:"تهران، خیابان ولیعصر"`
	Latitude     float64 `json:"latitude" example:"35.7219"`
	Longitude    float64 `json:"longitude" example:"51.3347"`
}

// LocationSearchItem is one selectable location candidate with coordinates for
// catalogue and map APIs.
type LocationSearchItem struct {
	ID           string  `json:"id" example:"tehran-valiasr"`
	LocationName string  `json:"location_name" example:"تهران، ولیعصر"`
	City         string  `json:"city" example:"تهران"`
	District     string  `json:"district" example:"ولیعصر"`
	Address      string  `json:"address" example:"تهران، خیابان ولیعصر"`
	Latitude     float64 `json:"latitude" example:"35.7219"`
	Longitude    float64 `json:"longitude" example:"51.3347"`
}

// LocationSearchResponse wraps deduplicated manual location search results.
type LocationSearchResponse struct {
	Items []LocationSearchItem `json:"items"`
}
