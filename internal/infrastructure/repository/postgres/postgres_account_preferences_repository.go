package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type accountPreferencesRepository struct {
	pool preferencesQuerier
}

type preferencesQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func NewAccountPreferencesRepository(pool preferencesQuerier) repository.AccountPreferencesRepository {
	return &accountPreferencesRepository{pool: pool}
}

func (r *accountPreferencesRepository) GetByUserID(ctx context.Context, userPublicID string) (model.AccountPreferences, error) {
	var prefs model.AccountPreferences
	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE(p.notifications_enabled, true),
			COALESCE(p.new_order_notifications_enabled, true),
			COALESCE(p.pickup_reminders_enabled, true)
		FROM users u
		LEFT JOIN user_preferences p ON p.user_id = u.id
		WHERE u.public_id = $1::uuid AND u.deleted_at IS NULL`,
		userPublicID,
	).Scan(&prefs.NotificationsEnabled, &prefs.NewOrderNotificationsEnabled, &prefs.PickupRemindersEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AccountPreferences{}, repository.ErrUserNotFound
	}
	return prefs, err
}

func (r *accountPreferencesRepository) UpdateByUserID(ctx context.Context, userPublicID string, update model.AccountPreferencesUpdate) (model.AccountPreferences, error) {
	var prefs model.AccountPreferences
	err := r.pool.QueryRow(ctx, `
		WITH target AS (
			SELECT id FROM users
			WHERE public_id = $1::uuid AND status = 'active' AND deleted_at IS NULL
		)
		INSERT INTO user_preferences (
			user_id,
			notifications_enabled,
			new_order_notifications_enabled,
			pickup_reminders_enabled
		)
		SELECT
			t.id,
			COALESCE($2, true),
			COALESCE($3, true),
			COALESCE($4, true)
		FROM target t
		ON CONFLICT (user_id) DO UPDATE SET
			notifications_enabled           = COALESCE($2, user_preferences.notifications_enabled),
			new_order_notifications_enabled = COALESCE($3, user_preferences.new_order_notifications_enabled),
			pickup_reminders_enabled        = COALESCE($4, user_preferences.pickup_reminders_enabled)
		RETURNING notifications_enabled, new_order_notifications_enabled, pickup_reminders_enabled`,
		userPublicID,
		update.NotificationsEnabled,
		update.NewOrderNotificationsEnabled,
		update.PickupRemindersEnabled,
	).Scan(&prefs.NotificationsEnabled, &prefs.NewOrderNotificationsEnabled, &prefs.PickupRemindersEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.AccountPreferences{}, repository.ErrUserNotFound
	}
	return prefs, err
}
