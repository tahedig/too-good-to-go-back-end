package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

const (
	maxProfileNameLength  = 100
	maxLocationNameLength = 120
)

type profileService struct {
	users repository.UserRepository
}

// NewProfileService creates a ProfileService backed by the account repository.
func NewProfileService(users repository.UserRepository) serviceinterface.ProfileService {
	return &profileService{users: users}
}

func (s *profileService) Get(ctx context.Context, userID string) (*model.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if errors.Is(err, repository.ErrUserNotFound) {
		return nil, exception.NewNotFound("user not found")
	}
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return user, nil
}

func (s *profileService) UpdateFullName(
	ctx context.Context,
	userID string,
	fullName string,
) (*model.User, error) {
	fullName = strings.TrimSpace(fullName)
	if utf8.RuneCountInString(fullName) == 0 || utf8.RuneCountInString(fullName) > maxProfileNameLength {
		return nil, exception.NewBadRequest("invalid display name", []exception.FieldError{{
			Field:   "display_name",
			Message: "must contain between 1 and 100 characters",
		}})
	}

	if err := s.users.UpdateFullName(ctx, userID, fullName); errors.Is(err, repository.ErrUserNotFound) {
		return nil, exception.NewNotFound("user not found")
	} else if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return s.Get(ctx, userID)
}

func (s *profileService) UpdateLocation(
	ctx context.Context,
	userID string,
	locationName string,
	latitude, longitude *float64,
) (*model.User, error) {
	trimmed, err := validateLocation(locationName, latitude, longitude)
	if err != nil {
		return nil, err
	}

	if err := s.users.UpdateLocation(ctx, userID, trimmed, latitude, longitude); errors.Is(err, repository.ErrUserNotFound) {
		return nil, exception.NewNotFound("user not found")
	} else if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return s.Get(ctx, userID)
}

func (s *profileService) UpdateProfile(
	ctx context.Context,
	userID string,
	displayName, locationName *string,
	latitude, longitude *float64,
) (*model.User, error) {
	if displayName == nil && locationName == nil && latitude == nil && longitude == nil {
		return nil, exception.NewBadRequest("no profile fields provided", []exception.FieldError{{
			Field:   "display_name",
			Message: "at least one profile field is required",
		}})
	}

	var trimmedName string
	if displayName != nil {
		trimmedName = strings.TrimSpace(*displayName)
		if utf8.RuneCountInString(trimmedName) == 0 || utf8.RuneCountInString(trimmedName) > maxProfileNameLength {
			return nil, exception.NewBadRequest("invalid display name", []exception.FieldError{{
				Field:   "display_name",
				Message: "must contain between 1 and 100 characters",
			}})
		}
	}

	var trimmedLoc string
	updatingLoc := locationName != nil || latitude != nil || longitude != nil
	if updatingLoc {
		if locationName == nil {
			return nil, exception.NewBadRequest("invalid location", []exception.FieldError{{
				Field:   "location_name",
				Message: "location_name is required when updating coordinates",
			}})
		}
		var err error
		trimmedLoc, err = validateLocation(*locationName, latitude, longitude)
		if err != nil {
			return nil, err
		}
	}

	if displayName != nil {
		if err := s.users.UpdateFullName(ctx, userID, trimmedName); errors.Is(err, repository.ErrUserNotFound) {
			return nil, exception.NewNotFound("user not found")
		} else if err != nil {
			return nil, exception.NewInternalServer(err)
		}
	}
	if updatingLoc {
		if err := s.users.UpdateLocation(ctx, userID, trimmedLoc, latitude, longitude); errors.Is(err, repository.ErrUserNotFound) {
			return nil, exception.NewNotFound("user not found")
		} else if err != nil {
			return nil, exception.NewInternalServer(err)
		}
	}
	return s.Get(ctx, userID)
}

func validateLocation(locationName string, latitude, longitude *float64) (string, error) {
	trimmed := strings.TrimSpace(locationName)
	if utf8.RuneCountInString(trimmed) == 0 || utf8.RuneCountInString(trimmed) > maxLocationNameLength {
		return "", exception.NewBadRequest("invalid location name", []exception.FieldError{{
			Field:   "location_name",
			Message: "must contain between 1 and 120 characters",
		}})
	}
	if (latitude == nil) != (longitude == nil) {
		return "", exception.NewBadRequest("invalid coordinates", []exception.FieldError{{
			Field:   "location",
			Message: "latitude and longitude must both be provided",
		}})
	}
	if latitude != nil && (*latitude < -90 || *latitude > 90 || *longitude < -180 || *longitude > 180) {
		return "", exception.NewBadRequest("invalid coordinates", []exception.FieldError{{
			Field:   "location",
			Message: "latitude or longitude is out of range",
		}})
	}
	return trimmed, nil
}
