package service

import (
	"context"
	"log/slog"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
)

type notificationService struct {
	prefs  serviceinterface.AccountPreferencesService
	sender serviceinterface.NotificationSender
	log    *slog.Logger
}

// NewNotificationService creates a NotificationService that always checks
// AccountPreferencesService.ShouldNotify before forwarding messages to sender.
func NewNotificationService(
	prefs serviceinterface.AccountPreferencesService,
	sender serviceinterface.NotificationSender,
	log *slog.Logger,
) serviceinterface.NotificationService {
	if sender == nil {
		sender = logNotificationSender{log: log}
	}
	return &notificationService{prefs: prefs, sender: sender, log: log}
}

func (s *notificationService) NotifyGeneral(ctx context.Context, userID, title, body string) error {
	return s.sendIfEnabled(ctx, serviceinterface.NotificationMessage{
		UserID: userID,
		Kind:   serviceinterface.NotificationGeneral,
		Title:  title,
		Body:   body,
	})
}

func (s *notificationService) NotifyNewOrder(ctx context.Context, vendorUserID, orderID string) error {
	return s.sendIfEnabled(ctx, serviceinterface.NotificationMessage{
		UserID:  vendorUserID,
		Kind:    serviceinterface.NotificationNewOrder,
		Title:   "سفارش جدید",
		Body:    "یک سفارش جدید ثبت شده است.",
		OrderID: orderID,
	})
}

func (s *notificationService) NotifyPickupReminder(ctx context.Context, userID, orderID string) error {
	return s.sendIfEnabled(ctx, serviceinterface.NotificationMessage{
		UserID:  userID,
		Kind:    serviceinterface.NotificationPickup,
		Title:   "یادآوری تحویل",
		Body:    "زمان تحویل سفارش شما نزدیک است.",
		OrderID: orderID,
	})
}

func (s *notificationService) sendIfEnabled(ctx context.Context, msg serviceinterface.NotificationMessage) error {
	if s.prefs != nil {
		allowed, err := s.prefs.ShouldNotify(ctx, msg.UserID, msg.Kind)
		if err != nil {
			return err
		}
		if !allowed {
			if s.log != nil {
				s.log.Info("notification skipped: disabled by user preference",
					"user_id", msg.UserID, "kind", msg.Kind, "order_id", msg.OrderID)
			}
			return nil
		}
	}
	return s.sender.Send(ctx, msg)
}

type logNotificationSender struct {
	log *slog.Logger
}

func (l logNotificationSender) Send(_ context.Context, msg serviceinterface.NotificationMessage) error {
	if l.log != nil {
		l.log.Info("notification queued",
			"user_id", msg.UserID, "kind", msg.Kind, "order_id", msg.OrderID)
	}
	return nil
}
