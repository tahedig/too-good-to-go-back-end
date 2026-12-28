package model

// AccountPreferences stores notification preferences per user.
// Defaults are true for all flags when no explicit row exists yet.
type AccountPreferences struct {
	NotificationsEnabled         bool
	NewOrderNotificationsEnabled bool
	PickupRemindersEnabled       bool
}

// AccountPreferencesUpdate holds optional preference patches.
type AccountPreferencesUpdate struct {
	NotificationsEnabled         *bool
	NewOrderNotificationsEnabled *bool
	PickupRemindersEnabled       *bool
}

// DefaultAccountPreferences returns the default enabled preferences.
func DefaultAccountPreferences() AccountPreferences {
	return AccountPreferences{
		NotificationsEnabled:         true,
		NewOrderNotificationsEnabled: true,
		PickupRemindersEnabled:       true,
	}
}
