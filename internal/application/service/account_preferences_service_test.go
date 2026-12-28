package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type fakeAccountPreferencesRepo struct {
	prefs      model.AccountPreferences
	err        error
	lastUpdate model.AccountPreferencesUpdate
}

func (f *fakeAccountPreferencesRepo) GetByUserID(_ context.Context, _ string) (model.AccountPreferences, error) {
	return f.prefs, f.err
}

func (f *fakeAccountPreferencesRepo) UpdateByUserID(_ context.Context, _ string, update model.AccountPreferencesUpdate) (model.AccountPreferences, error) {
	f.lastUpdate = update
	if f.err != nil {
		return model.AccountPreferences{}, f.err
	}
	if update.NotificationsEnabled != nil {
		f.prefs.NotificationsEnabled = *update.NotificationsEnabled
	}
	if update.NewOrderNotificationsEnabled != nil {
		f.prefs.NewOrderNotificationsEnabled = *update.NewOrderNotificationsEnabled
	}
	if update.PickupRemindersEnabled != nil {
		f.prefs.PickupRemindersEnabled = *update.PickupRemindersEnabled
	}
	return f.prefs, nil
}

func TestAccountPreferencesService(t *testing.T) {
	falseVal := false
	trueVal := true

	t.Run("customer update validates role-scoped fields and persists", func(t *testing.T) {
		repo := &fakeAccountPreferencesRepo{prefs: model.DefaultAccountPreferences()}
		svc := NewAccountPreferencesService(repo)

		// Customer cannot set vendor-only field.
		_, err := svc.Update(context.Background(), "cust-1", enum.RoleCustomer, model.AccountPreferencesUpdate{
			NewOrderNotificationsEnabled: &falseVal,
		})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for vendor field on customer, got %v", err)
		}

		// Empty update rejected.
		_, err = svc.Update(context.Background(), "cust-1", enum.RoleCustomer, model.AccountPreferencesUpdate{})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for empty update, got %v", err)
		}

		// Valid customer update.
		got, err := svc.Update(context.Background(), "cust-1", enum.RoleCustomer, model.AccountPreferencesUpdate{
			NotificationsEnabled:   &falseVal,
			PickupRemindersEnabled: &trueVal,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.NotificationsEnabled || !got.PickupRemindersEnabled {
			t.Fatalf("unexpected saved prefs: %+v", got)
		}

		notifyGeneral, err := svc.ShouldNotify(context.Background(), "cust-1", serviceinterface.NotificationGeneral)
		if err != nil || notifyGeneral {
			t.Fatalf("expected general notify=false, got %v err=%v", notifyGeneral, err)
		}
		notifyPickup, err := svc.ShouldNotify(context.Background(), "cust-1", serviceinterface.NotificationPickup)
		if err != nil || !notifyPickup {
			t.Fatalf("expected pickup notify=true, got %v err=%v", notifyPickup, err)
		}
	})

	t.Run("vendor update validates role-scoped fields and persists", func(t *testing.T) {
		repo := &fakeAccountPreferencesRepo{prefs: model.DefaultAccountPreferences()}
		svc := NewAccountPreferencesService(repo)

		// Vendor cannot set customer-only field.
		_, err := svc.Update(context.Background(), "vend-1", enum.RoleVendor, model.AccountPreferencesUpdate{
			NotificationsEnabled: &falseVal,
		})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for customer field on vendor, got %v", err)
		}

		got, err := svc.Update(context.Background(), "vend-1", enum.RoleVendor, model.AccountPreferencesUpdate{
			NewOrderNotificationsEnabled: &falseVal,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.NewOrderNotificationsEnabled || !got.PickupRemindersEnabled {
			t.Fatalf("unexpected vendor prefs: %+v", got)
		}

		notifyNewOrder, err := svc.ShouldNotify(context.Background(), "vend-1", serviceinterface.NotificationNewOrder)
		if err != nil || notifyNewOrder {
			t.Fatalf("expected new order notify=false, got %v err=%v", notifyNewOrder, err)
		}
	})

	t.Run("maps not found and internal errors", func(t *testing.T) {
		svc := NewAccountPreferencesService(&fakeAccountPreferencesRepo{err: repository.ErrUserNotFound})
		_, err := svc.Get(context.Background(), "missing")
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusNotFound {
			t.Fatalf("expected 404, got %v", err)
		}

		svc = NewAccountPreferencesService(&fakeAccountPreferencesRepo{err: errors.New("boom")})
		_, err = svc.Get(context.Background(), "err")
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %v", err)
		}
	})
}
