package serviceinterface

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

// NotificationPreferenceKind identifies a preference flag checked before sending notifications.
type NotificationPreferenceKind string

const (
	NotificationGeneral  NotificationPreferenceKind = "notifications"
	NotificationNewOrder NotificationPreferenceKind = "new_order_notifications"
	NotificationPickup   NotificationPreferenceKind = "pickup_reminders"
)

type AccountPreferencesService interface {
	Get(ctx context.Context, userID string) (model.AccountPreferences, error)
	Update(ctx context.Context, userID string, role enum.Role, update model.AccountPreferencesUpdate) (model.AccountPreferences, error)
	// ShouldNotify reports whether the user has opted in to the given notification type.
	ShouldNotify(ctx context.Context, userID string, kind NotificationPreferenceKind) (bool, error)
}
