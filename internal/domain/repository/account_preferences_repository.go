package repository

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type AccountPreferencesRepository interface {
	GetByUserID(ctx context.Context, userPublicID string) (model.AccountPreferences, error)
	UpdateByUserID(ctx context.Context, userPublicID string, update model.AccountPreferencesUpdate) (model.AccountPreferences, error)
}
