package postgres

import (
	"context"
	"errors"
	"time"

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
const visibleStoreCommentAuthor = "u.deleted_at IS NULL AND u.status <> 'deleted'"

const storeCommentColumns = `c.public_id::text, u.public_id::text, c.body, c.created_at, c.updated_at,
	NULLIF(btrim(u.full_name), ''),
	(SELECT count(*) FROM store_comment_likes l WHERE l.comment_id = c.public_id),
	EXISTS (SELECT 1 FROM store_comment_likes l WHERE l.comment_id = c.public_id AND l.user_id = viewer.id),
	EXISTS (SELECT 1 FROM store_comment_reports rep WHERE rep.comment_id = c.public_id AND rep.reporter_id = viewer.public_id),
	reply.body, reply.created_at, reply.updated_at`

func (r *storeCommentRepository) List(ctx context.Context, storeID, viewerID string, limit int, offset int64) (model.StoreCommentPage, error) {
	return r.listWithFilter(ctx, storeID, viewerID, limit, offset, visibleStoreCommentStore)
}

func (r *storeCommentRepository) ListForAdmin(ctx context.Context, storeID, viewerID string, limit int, offset int64) (model.StoreCommentPage, error) {
	return r.listWithFilter(ctx, storeID, viewerID, limit, offset, `s.deleted_at IS NULL`)
}

func (r *storeCommentRepository) listWithFilter(ctx context.Context, storeID, viewerID string, limit int, offset int64, storeFilter string) (model.StoreCommentPage, error) {
	var page model.StoreCommentPage
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `
			SELECT s.id,
			  (SELECT count(*) FROM store_comments c
			   JOIN users u ON u.id = c.author_id AND `+visibleStoreCommentAuthor+`
			   WHERE c.store_id = s.id)
			FROM stores s WHERE s.public_id = $1 AND `+storeFilter, storeID).Scan(&id, &page.TotalCount)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.ErrStoreCommentNotFound
		}
		if err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT `+storeCommentColumns+`
			FROM store_comments c
			JOIN users u ON u.id = c.author_id AND `+visibleStoreCommentAuthor+`
			LEFT JOIN users viewer ON viewer.public_id = NULLIF($2, '')::uuid
			LEFT JOIN store_comment_replies reply ON reply.comment_id = c.public_id
			WHERE c.store_id = $1
			ORDER BY c.created_at DESC, c.public_id DESC
			LIMIT $3 OFFSET $4`, id, viewerID, limit, offset)
		if err != nil {
			return err
		}
		page.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.StoreComment, error) {
			return scanStoreComment(row)
		})
		return err
	})
	return page, err
}

func (r *storeCommentRepository) Get(ctx context.Context, storeID, commentID, viewerID string) (model.StoreComment, error) {
	return r.getWithFilter(ctx, storeID, commentID, viewerID, visibleStoreCommentStore)
}

func (r *storeCommentRepository) GetForAdmin(ctx context.Context, storeID, commentID, viewerID string) (model.StoreComment, error) {
	return r.getWithFilter(ctx, storeID, commentID, viewerID, `s.deleted_at IS NULL`)
}

func (r *storeCommentRepository) getWithFilter(ctx context.Context, storeID, commentID, viewerID, storeFilter string) (model.StoreComment, error) {
	return scanStoreComment(r.pool.QueryRow(ctx, `
		SELECT `+storeCommentColumns+`
		FROM stores s
		JOIN store_comments c ON c.store_id = s.id
		JOIN users u ON u.id = c.author_id AND `+visibleStoreCommentAuthor+`
		LEFT JOIN users viewer ON viewer.public_id = NULLIF($3, '')::uuid
		LEFT JOIN store_comment_replies reply ON reply.comment_id = c.public_id
		WHERE s.public_id = $1 AND c.public_id = $2 AND `+storeFilter, storeID, commentID, viewerID))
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
		FROM inserted c JOIN users u ON u.id = c.author_id
		JOIN users viewer ON viewer.id = c.author_id
		LEFT JOIN store_comment_replies reply ON reply.comment_id = c.public_id`, storeID, authorID, body))
}

func (r *storeCommentRepository) Update(ctx context.Context, storeID, commentID, authorID, body string) (model.StoreComment, error) {
	return scanStoreComment(r.pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE store_comments c SET body = $4
			FROM stores s, users u
			WHERE c.store_id = s.id AND c.author_id = u.id
			  AND s.public_id = $1 AND c.public_id = $2 AND u.public_id = $3
			  AND `+visibleStoreCommentStore+` AND u.status = 'active' AND u.deleted_at IS NULL
			RETURNING c.*
		)
		SELECT `+storeCommentColumns+`
		FROM updated c JOIN users u ON u.id = c.author_id
		JOIN users viewer ON viewer.id = c.author_id
		LEFT JOIN store_comment_replies reply ON reply.comment_id = c.public_id`, storeID, commentID, authorID, body))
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
	var replyBody *string
	var replyCreatedAt, replyUpdatedAt *time.Time
	err := row.Scan(&c.ID, &c.AuthorID, &c.Body, &c.CreatedAt, &c.UpdatedAt,
		&c.AuthorDisplayName, &c.LikeCount, &c.LikedByViewer, &c.ReportedByViewer,
		&replyBody, &replyCreatedAt, &replyUpdatedAt)
	// All reply fields are non-null when the joined row exists.
	if err == nil && replyBody != nil {
		c.Reply = &model.StoreCommentReply{Body: *replyBody, CreatedAt: *replyCreatedAt, UpdatedAt: *replyUpdatedAt}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = repository.ErrStoreCommentNotFound
	}
	return c, err
}
