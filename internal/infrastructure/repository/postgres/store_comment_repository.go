package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type storeCommentRepository struct {
	pool *pgxpool.Pool
}

func NewStoreCommentRepository(pool *pgxpool.Pool) repository.StoreCommentRepository {
	return &storeCommentRepository{pool: pool}
}

const visibleStoreCommentStore = `s.status = 'approved' AND s.deleted_at IS NULL`
const storeCommentColumns = `c.public_id::text, u.public_id::text, c.body, c.created_at, c.updated_at`

func (r *storeCommentRepository) List(ctx context.Context, storeID string, limit int, offset int64) ([]model.StoreComment, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+storeCommentColumns+`
		FROM stores s
		JOIN store_comments c ON c.store_id = s.id
		JOIN users u ON u.id = c.author_id AND u.deleted_at IS NULL AND u.status <> 'deleted'
		WHERE s.public_id = $1 AND `+visibleStoreCommentStore+`
		ORDER BY c.created_at DESC, c.public_id DESC
		LIMIT $2 OFFSET $3`, storeID, limit, offset)
	if err != nil {
		return nil, err
	}
	comments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.StoreComment, error) {
		return scanStoreComment(row)
	})
	if err != nil || len(comments) != 0 {
		return comments, err
	}

	// An empty page is distinct from an unavailable store.
	var exists bool
	err = r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM stores s WHERE s.public_id = $1 AND `+visibleStoreCommentStore+`)`,
		storeID).Scan(&exists)
	if err == nil && !exists {
		err = repository.ErrStoreCommentNotFound
	}
	return comments, err
}

func (r *storeCommentRepository) Get(ctx context.Context, storeID, commentID string) (model.StoreComment, error) {
	return scanStoreComment(r.pool.QueryRow(ctx, `
		SELECT `+storeCommentColumns+`
		FROM stores s
		JOIN store_comments c ON c.store_id = s.id
		JOIN users u ON u.id = c.author_id AND u.deleted_at IS NULL AND u.status <> 'deleted'
		WHERE s.public_id = $1 AND c.public_id = $2 AND `+visibleStoreCommentStore, storeID, commentID))
}

func (r *storeCommentRepository) Create(ctx context.Context, storeID, authorID, body string) (model.StoreComment, error) {
	return scanStoreComment(r.pool.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO store_comments (store_id, author_id, body)
			SELECT s.id, u.id, $3
			FROM stores s CROSS JOIN users u
			WHERE s.public_id = $1 AND `+visibleStoreCommentStore+`
			  AND u.public_id = $2 AND u.status = 'active' AND u.deleted_at IS NULL
			RETURNING *
		)
		SELECT `+storeCommentColumns+`
		FROM inserted c JOIN users u ON u.id = c.author_id`, storeID, authorID, body))
}

func (r *storeCommentRepository) Update(ctx context.Context, storeID, commentID, authorID, body string) (model.StoreComment, error) {
	return scanStoreComment(r.pool.QueryRow(ctx, `
		UPDATE store_comments c SET body = $4
		FROM stores s, users u
		WHERE c.store_id = s.id AND c.author_id = u.id
		  AND s.public_id = $1 AND c.public_id = $2 AND u.public_id = $3
		  AND `+visibleStoreCommentStore+` AND u.status = 'active' AND u.deleted_at IS NULL
		RETURNING `+storeCommentColumns, storeID, commentID, authorID, body))
}

func (r *storeCommentRepository) Delete(ctx context.Context, storeID, commentID, authorID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM store_comments c USING stores s, users u
		WHERE c.store_id = s.id AND c.author_id = u.id
		  AND s.public_id = $1 AND c.public_id = $2 AND u.public_id = $3
		  AND u.status = 'active' AND u.deleted_at IS NULL`, storeID, commentID, authorID)
	if err == nil && tag.RowsAffected() == 0 {
		return repository.ErrStoreCommentNotFound
	}
	return err
}

func scanStoreComment(row pgx.Row) (model.StoreComment, error) {
	var c model.StoreComment
	err := row.Scan(&c.ID, &c.AuthorID, &c.Body, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = repository.ErrStoreCommentNotFound
	}
	return c, err
}
