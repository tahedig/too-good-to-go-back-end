package dto

// ProfileResponse contains the verified phone, editable display name, and preferred location.
type ProfileResponse struct {
	UserID       string   `json:"user_id" example:"5f0c6d1e-8b7a-4c1e-9a3f-2d4b6c8e0a12"`
	DisplayName  string   `json:"display_name" example:"Sam Example"`
	Phone        string   `json:"phone" example:"+989123456789"`
	LocationName string   `json:"location_name,omitempty" example:"تهران، ولیعصر"`
	Latitude     *float64 `json:"latitude,omitempty" example:"35.7219"`
	Longitude    *float64 `json:"longitude,omitempty" example:"51.3347"`
}

// UpdateProfileRequest contains customer-editable profile fields.
type UpdateProfileRequest struct {
	DisplayName  *string  `json:"display_name,omitempty"`
	LocationName *string  `json:"location_name,omitempty"`
	Latitude     *float64 `json:"latitude,omitempty"`
	Longitude    *float64 `json:"longitude,omitempty"`
}

// CustomerLocationResponse represents the customer's preferred location.
type CustomerLocationResponse struct {
	LocationName string   `json:"location_name" example:"تهران، ولیعصر"`
	Latitude     *float64 `json:"latitude,omitempty" example:"35.7219"`
	Longitude    *float64 `json:"longitude,omitempty" example:"51.3347"`
}

// UpdateCustomerLocationRequest sets or updates the customer's preferred location.
type UpdateCustomerLocationRequest struct {
	LocationName string   `json:"location_name" example:"تهران، ولیعصر"`
	Latitude     *float64 `json:"latitude,omitempty" example:"35.7219"`
	Longitude    *float64 `json:"longitude,omitempty" example:"51.3347"`
}
