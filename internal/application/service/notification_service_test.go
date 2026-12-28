package service

import (
	"context"
	"errors"
	"testing"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type spyNotificationSender struct {
	sent []serviceinterface.NotificationMessage
	err  error
}

func (s *spyNotificationSender) Send(_ context.Context, msg serviceinterface.NotificationMessage) error {
	s.sent = append(s.sent, msg)
	return s.err
}

func TestNotificationServiceRespectsPreferences(t *testing.T) {
	t.Run("new order notification skipped when disabled and delivered when enabled", func(t *testing.T) {
		repo := &fakeAccountPreferencesRepo{
			prefs: model.AccountPreferences{
				NotificationsEnabled:         true,
				NewOrderNotificationsEnabled: false,
				PickupRemindersEnabled:       true,
			},
		}
		sender := &spyNotificationSender{}
		svc := NewNotificationService(NewAccountPreferencesService(repo), sender, nil)

		if err := svc.NotifyNewOrder(context.Background(), "vendor-1", "order-1"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sender.sent) != 0 {
			t.Fatalf("expected 0 notifications sent when disabled, got %d", len(sender.sent))
		}

		repo.prefs.NewOrderNotificationsEnabled = true
		if err := svc.NotifyNewOrder(context.Background(), "vendor-1", "order-2"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sender.sent) != 1 || sender.sent[0].Kind != serviceinterface.NotificationNewOrder || sender.sent[0].OrderID != "order-2" {
			t.Fatalf("unexpected sent notifications: %+v", sender.sent)
		}
	})

	t.Run("pickup reminder skipped when disabled and delivered when enabled", func(t *testing.T) {
		repo := &fakeAccountPreferencesRepo{
			prefs: model.AccountPreferences{
				NotificationsEnabled:         true,
				NewOrderNotificationsEnabled: true,
				PickupRemindersEnabled:       false,
			},
		}
		sender := &spyNotificationSender{}
		svc := NewNotificationService(NewAccountPreferencesService(repo), sender, nil)

		if err := svc.NotifyPickupReminder(context.Background(), "customer-1", "order-10"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sender.sent) != 0 {
			t.Fatalf("expected 0 pickup reminders sent when disabled, got %d", len(sender.sent))
		}

		repo.prefs.PickupRemindersEnabled = true
		if err := svc.NotifyPickupReminder(context.Background(), "customer-1", "order-11"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sender.sent) != 1 || sender.sent[0].Kind != serviceinterface.NotificationPickup || sender.sent[0].UserID != "customer-1" {
			t.Fatalf("unexpected sent reminders: %+v", sender.sent)
		}
	})

	t.Run("general notification skipped when disabled and propagates preference error", func(t *testing.T) {
		repo := &fakeAccountPreferencesRepo{
			prefs: model.AccountPreferences{NotificationsEnabled: false},
		}
		sender := &spyNotificationSender{}
		svc := NewNotificationService(NewAccountPreferencesService(repo), sender, nil)

		if err := svc.NotifyGeneral(context.Background(), "customer-1", "Title", "Body"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(sender.sent) != 0 {
			t.Fatalf("expected 0 general notifications sent when disabled, got %d", len(sender.sent))
		}

		repo.err = errors.New("db down")
		if err := svc.NotifyGeneral(context.Background(), "customer-1", "Title", "Body"); err == nil {
			t.Fatal("expected error when preference lookup fails")
		}
		if len(sender.sent) != 0 {
			t.Fatalf("expected no send on preference lookup error, got %d", len(sender.sent))
		}
	})
}
