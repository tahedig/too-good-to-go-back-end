package serviceinterface

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

// ProfileService reads and updates the authenticated user's editable profile and preferred location.
type ProfileService interface {
	Get(ctx context.Context, userID string) (*model.User, error)
	UpdateFullName(ctx context.Context, userID, fullName string) (*model.User, error)
	UpdateLocation(ctx context.Context, userID, locationName string, latitude, longitude *float64) (*model.User, error)
	UpdateProfile(ctx context.Context, userID string, displayName, locationName *string, latitude, longitude *float64) (*model.User, error)
}
