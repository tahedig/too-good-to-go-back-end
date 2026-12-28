package dto

// CustomerPreferencesResponse is returned for customer account preferences.
type CustomerPreferencesResponse struct {
	NotificationsEnabled   bool `json:"notifications_enabled"`
	PickupRemindersEnabled bool `json:"pickup_reminders_enabled"`
}

// VendorPreferencesResponse is returned for vendor account preferences.
type VendorPreferencesResponse struct {
	NewOrderNotificationsEnabled bool `json:"new_order_notifications_enabled"`
	PickupRemindersEnabled       bool `json:"pickup_reminders_enabled"`
}

// UpdateAccountPreferencesRequest supports partial updates for customer or vendor preferences.
type UpdateAccountPreferencesRequest struct {
	NotificationsEnabled         *bool `json:"notifications_enabled,omitempty"`
	NewOrderNotificationsEnabled *bool `json:"new_order_notifications_enabled,omitempty"`
	PickupRemindersEnabled       *bool `json:"pickup_reminders_enabled,omitempty"`
}

// AdminProfileResponse exposes the authenticated admin's profile.
type AdminProfileResponse struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
	Phone       string `json:"phone"`
	Role        string `json:"role"`
}

// UpdateAdminProfileRequest allows updating only the admin's display name.
// Phone and role are intentionally excluded and protected.
type UpdateAdminProfileRequest struct {
	DisplayName string `json:"display_name" binding:"required"`
}
