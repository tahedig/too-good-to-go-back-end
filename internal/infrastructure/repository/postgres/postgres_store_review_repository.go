package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type storeReviewRepository struct {
	pool *pgxpool.Pool
}

func NewStoreReviewRepository(pool *pgxpool.Pool) repository.StoreReviewRepository {
	return &storeReviewRepository{pool: pool}
}

const storeReviewColumns = `r.public_id::text, r.rating, r.body, r.created_at, r.updated_at`

const customerReviewOrder = `o.public_id = $1 AND u.public_id = $2 AND u.status = 'active' AND u.deleted_at IS NULL`

func (r *storeReviewRepository) List(ctx context.Context, storeID string, limit int, offset int64) (model.StoreReviewPage, error) {
	return r.listWithFilter(ctx, storeID, limit, offset, `s.status = 'approved' AND s.deleted_at IS NULL`)
}

func (r *storeReviewRepository) ListForAdmin(ctx context.Context, storeID string, limit int, offset int64) (model.StoreReviewPage, error) {
	return r.listWithFilter(ctx, storeID, limit, offset, `s.deleted_at IS NULL`)
}

func (r *storeReviewRepository) listWithFilter(ctx context.Context, storeID string, limit int, offset int64, storeFilter string) (model.StoreReviewPage, error) {
	var page model.StoreReviewPage
	// Keep the rating summary and page in the same snapshot.
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `
			SELECT s.id, COALESCE(round(avg(r.rating), 2), 0)::float8, count(r.order_id)
			FROM stores s LEFT JOIN store_reviews r ON r.store_id = s.id
			WHERE s.public_id = $1 AND `+storeFilter+`
			GROUP BY s.id`, storeID).Scan(&id, &page.RatingAvg, &page.RatingCount)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.ErrStoreReviewNotFound
		}
		if err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT `+storeReviewColumns+` FROM store_reviews r
			WHERE r.store_id = $1
			ORDER BY r.created_at DESC, r.public_id DESC
			LIMIT $2 OFFSET $3`, id, limit, offset)
		if err != nil {
			return err
		}
		page.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.StoreReview, error) {
			return scanStoreReview(row)
		})
		return err
	})
	return page, err
}

func (r *storeReviewRepository) Get(ctx context.Context, orderID, customerID string) (model.StoreReview, error) {
	return scanStoreReview(r.pool.QueryRow(ctx, `
		SELECT `+storeReviewColumns+`
		FROM orders o JOIN users u ON u.id = o.user_id
		JOIN store_reviews r ON r.order_id = o.id
		WHERE `+customerReviewOrder, orderID, customerID))
}

func (r *storeReviewRepository) Create(ctx context.Context, orderID, customerID string, rating int16, body string) (model.StoreReview, error) {
	var review model.StoreReview
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var id, storeID int64
		var completed bool
		err := tx.QueryRow(ctx, `
			SELECT o.id, o.store_id, o.status = 'completed'
			FROM orders o JOIN users u ON u.id = o.user_id
			WHERE `+customerReviewOrder+` FOR SHARE OF o, u`, orderID, customerID).Scan(&id, &storeID, &completed)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.ErrStoreReviewNotFound
		}
		if err != nil {
			return err
		}
		if !completed {
			return repository.ErrReviewOrderOpen
		}

		review, err = scanStoreReview(tx.QueryRow(ctx, `
			INSERT INTO store_reviews AS r (order_id, store_id, rating, body)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (order_id) DO NOTHING
			RETURNING `+storeReviewColumns, id, storeID, rating, body))
		if errors.Is(err, repository.ErrStoreReviewNotFound) {
			return repository.ErrStoreReviewExists
		}
		return err
	})
	return review, err
}

func (r *storeReviewRepository) Update(ctx context.Context, orderID, customerID string, update model.StoreReviewUpdate) (model.StoreReview, error) {
	return scanStoreReview(r.pool.QueryRow(ctx, `
		UPDATE store_reviews r
		SET rating = COALESCE($3, r.rating), body = COALESCE($4, r.body)
		FROM orders o JOIN users u ON u.id = o.user_id
		WHERE r.order_id = o.id AND `+customerReviewOrder+`
		RETURNING `+storeReviewColumns, orderID, customerID, update.Rating, update.Body))
}

func (r *storeReviewRepository) Delete(ctx context.Context, orderID, customerID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM store_reviews r
		USING orders o JOIN users u ON u.id = o.user_id
		WHERE r.order_id = o.id AND `+customerReviewOrder, orderID, customerID)
	if err == nil && tag.RowsAffected() == 0 {
		return repository.ErrStoreReviewNotFound
	}
	return err
}

func scanStoreReview(row pgx.Row) (model.StoreReview, error) {
	var review model.StoreReview
	err := row.Scan(&review.ID, &review.Rating, &review.Body, &review.CreatedAt, &review.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.StoreReview{}, repository.ErrStoreReviewNotFound
	}
	return review, err
}
