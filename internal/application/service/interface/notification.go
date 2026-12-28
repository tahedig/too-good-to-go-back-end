package serviceinterface

import (
	"context"
	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
)

type NotificationInbox interface {
	ListNotifications(context.Context, string, int, int64) ([]dto.AccountNotificationResponse, error)
}

// NotificationMessage represents a notification ready for delivery.
type NotificationMessage struct {
	UserID  string
	Kind    NotificationPreferenceKind
	Title   string
	Body    string
	OrderID string
}

// NotificationSender delivers a notification through an underlying channel
// (push, email, SMS, etc.).
type NotificationSender interface {
	Send(ctx context.Context, msg NotificationMessage) error
}

// NotificationService gates notification delivery on AccountPreferencesService.ShouldNotify.
type NotificationService interface {
	NotifyGeneral(ctx context.Context, userID, title, body string) error
	NotifyNewOrder(ctx context.Context, vendorUserID, orderID string) error
	NotifyPickupReminder(ctx context.Context, userID, orderID string) error
}
