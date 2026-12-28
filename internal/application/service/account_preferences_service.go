package service

import (
	"context"
	"errors"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type accountPreferencesService struct {
	repo repository.AccountPreferencesRepository
}

func NewAccountPreferencesService(repo repository.AccountPreferencesRepository) serviceinterface.AccountPreferencesService {
	return &accountPreferencesService{repo: repo}
}

func (s *accountPreferencesService) Get(ctx context.Context, userID string) (model.AccountPreferences, error) {
	prefs, err := s.repo.GetByUserID(ctx, userID)
	if errors.Is(err, repository.ErrUserNotFound) {
		return model.AccountPreferences{}, exception.NewNotFound("user not found")
	}
	if err != nil {
		return model.AccountPreferences{}, exception.NewInternalServer(err)
	}
	return prefs, nil
}

func (s *accountPreferencesService) Update(ctx context.Context, userID string, role enum.Role, update model.AccountPreferencesUpdate) (model.AccountPreferences, error) {
	switch role {
	case enum.RoleCustomer:
		if update.NewOrderNotificationsEnabled != nil {
			return model.AccountPreferences{}, exception.NewBadRequest("new_order_notifications_enabled is only available for vendors", nil)
		}
		if update.NotificationsEnabled == nil && update.PickupRemindersEnabled == nil {
			return model.AccountPreferences{}, exception.NewBadRequest("at least one preference field is required", nil)
		}
	case enum.RoleVendor:
		if update.NotificationsEnabled != nil {
			return model.AccountPreferences{}, exception.NewBadRequest("notifications_enabled is only available for customers", nil)
		}
		if update.NewOrderNotificationsEnabled == nil && update.PickupRemindersEnabled == nil {
			return model.AccountPreferences{}, exception.NewBadRequest("at least one preference field is required", nil)
		}
	default:
		if update.NotificationsEnabled == nil && update.NewOrderNotificationsEnabled == nil && update.PickupRemindersEnabled == nil {
			return model.AccountPreferences{}, exception.NewBadRequest("at least one preference field is required", nil)
		}
	}

	prefs, err := s.repo.UpdateByUserID(ctx, userID, update)
	if errors.Is(err, repository.ErrUserNotFound) {
		return model.AccountPreferences{}, exception.NewNotFound("user not found")
	}
	if err != nil {
		return model.AccountPreferences{}, exception.NewInternalServer(err)
	}
	return prefs, nil
}

func (s *accountPreferencesService) ShouldNotify(ctx context.Context, userID string, kind serviceinterface.NotificationPreferenceKind) (bool, error) {
	prefs, err := s.Get(ctx, userID)
	if err != nil {
		return false, err
	}
	switch kind {
	case serviceinterface.NotificationGeneral:
		return prefs.NotificationsEnabled, nil
	case serviceinterface.NotificationNewOrder:
		return prefs.NewOrderNotificationsEnabled, nil
	case serviceinterface.NotificationPickup:
		return prefs.PickupRemindersEnabled, nil
	default:
		return false, nil
	}
}
