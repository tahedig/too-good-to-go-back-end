package postgres

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
)

// NotificationWorker delivers durable order jobs to each recipient's in-app inbox.
// Preference checks, inbox inserts and job completion share one transaction.
type NotificationWorker struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

func NewNotificationWorker(pool *pgxpool.Pool, log *slog.Logger) *NotificationWorker {
	return &NotificationWorker{pool: pool, log: log}
}

func (w *NotificationWorker) ListNotifications(ctx context.Context, userID string, limit int, offset int64) ([]dto.AccountNotificationResponse, error) {
	rows, err := w.pool.Query(ctx, `
		SELECT n.public_id::text, n.kind, n.title, n.body, o.public_id::text, n.created_at
		FROM account_notifications n
		JOIN users u ON u.id = n.user_id AND u.status = 'active' AND u.deleted_at IS NULL
		JOIN orders o ON o.id = n.order_id
		WHERE u.public_id = $1
		ORDER BY n.created_at DESC, n.public_id DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (dto.AccountNotificationResponse, error) {
		var item dto.AccountNotificationResponse
		err := row.Scan(&item.ID, &item.Kind, &item.Title, &item.Body, &item.OrderID, &item.CreatedAt)
		return item, err
	})
}

func (w *NotificationWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		cycleCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := w.deliver(cycleCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			w.log.Error("notification delivery cycle failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *NotificationWorker) deliver(ctx context.Context) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		// Queue reminders for both the customer and the store owner during the
		// 30 minutes before the earliest pickup window of a confirmed order.
		_, err := tx.Exec(ctx, `
			INSERT INTO notification_jobs (user_id, order_id, kind)
			SELECT recipients.user_id, o.id, 'pickup_reminders'
			FROM orders o
			JOIN stores s ON s.id = o.store_id
			JOIN vendors v ON v.id = s.vendor_id
			JOIN order_items oi ON oi.order_id = o.id
			JOIN offers f ON f.id = oi.offer_id
			CROSS JOIN LATERAL (VALUES (o.user_id), (v.owner_user_id)) recipients(user_id)
			WHERE o.status IN ('paid', 'ready')
			GROUP BY o.id, recipients.user_id
			HAVING min(f.pickup_start) > now()
			   AND min(f.pickup_start) <= now() + interval '30 minutes'
			ON CONFLICT (user_id, order_id, kind) DO NOTHING`)
		if err != nil {
			return err
		}

		// Keep finished, cancelled and inactive-account jobs out of delivery.
		_, err = tx.Exec(ctx, `
			UPDATE notification_jobs j SET finished_at = now()
			FROM orders o, users u
			WHERE j.order_id = o.id AND j.user_id = u.id AND j.finished_at IS NULL
			  AND (o.status NOT IN ('paid', 'ready') OR u.deleted_at IS NOT NULL
			       OR u.status <> 'active'
			       OR (j.kind = 'pickup_reminders' AND NOT EXISTS (
			           SELECT 1 FROM order_items oi JOIN offers f ON f.id = oi.offer_id
			           WHERE oi.order_id = o.id GROUP BY oi.order_id
			           HAVING min(f.pickup_start) > now())))`)
		if err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT j.id, u.public_id::text, o.public_id::text, j.kind
			FROM notification_jobs j
			JOIN users u ON u.id = j.user_id
			JOIN orders o ON o.id = j.order_id
			WHERE j.finished_at IS NULL AND o.status IN ('paid', 'ready')
			  AND u.status = 'active' AND u.deleted_at IS NULL
			ORDER BY j.id LIMIT 50
			FOR UPDATE OF j SKIP LOCKED FOR SHARE OF o, u SKIP LOCKED`)
		if err != nil {
			return err
		}
		type job struct {
			id                    int64
			userID, orderID, kind string
		}
		jobs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (job, error) {
			var item job
			err := row.Scan(&item.id, &item.userID, &item.orderID, &item.kind)
			return item, err
		})
		if err != nil {
			return err
		}
		prefs := service.NewAccountPreferencesService(NewAccountPreferencesRepository(tx))
		for _, item := range jobs {
			sender := &inboxNotificationSender{tx: tx}
			notifications := service.NewNotificationService(prefs, sender, w.log)
			if item.kind == string(serviceinterface.NotificationNewOrder) {
				err = notifications.NotifyNewOrder(ctx, item.userID, item.orderID)
			} else {
				err = notifications.NotifyPickupReminder(ctx, item.userID, item.orderID)
			}
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE notification_jobs
				SET finished_at = now(), delivered = $2 WHERE id = $1`, item.id, sender.delivered)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

type inboxNotificationSender struct {
	tx        pgx.Tx
	delivered bool
}

func (s *inboxNotificationSender) Send(ctx context.Context, msg serviceinterface.NotificationMessage) error {
	_, err := s.tx.Exec(ctx, `
		INSERT INTO account_notifications (user_id, order_id, kind, title, body)
		SELECT u.id, o.id, $3, $4, $5 FROM users u CROSS JOIN orders o
		WHERE u.public_id = $1 AND o.public_id = $2
		ON CONFLICT (user_id, order_id, kind) DO NOTHING`,
		msg.UserID, msg.OrderID, string(msg.Kind), msg.Title, msg.Body)
	if err == nil {
		s.delivered = true
	}
	return err
}
