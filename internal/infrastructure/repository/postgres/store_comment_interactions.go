package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

const commentInteractionTarget = `
	FROM stores s
	JOIN vendors v ON v.id = s.vendor_id
	JOIN store_comments c ON c.store_id = s.id
	JOIN users u ON u.id = c.author_id AND ` + visibleStoreCommentAuthor + `
	JOIN users actor ON actor.public_id = $3 AND actor.status = 'active' AND actor.deleted_at IS NULL
	WHERE s.public_id = $1 AND c.public_id = $2 AND ` + visibleStoreCommentStore

func (r *storeCommentRepository) SetLike(ctx context.Context, storeID, commentID, viewerID string, liked bool) (model.StoreCommentLike, error) {
	result := model.StoreCommentLike{LikedByViewer: liked}
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// Serialize like changes for this comment before reading the resulting count.
		var userID int64
		err := tx.QueryRow(ctx, `SELECT actor.id`+commentInteractionTarget+` FOR NO KEY UPDATE OF c`,
			storeID, commentID, viewerID).Scan(&userID)
		if err != nil {
			return commentInteractionError(err)
		}

		if liked {
			_, err = tx.Exec(ctx, `INSERT INTO store_comment_likes (comment_id, user_id)
				VALUES ($1, $2) ON CONFLICT (comment_id, user_id) DO NOTHING`, commentID, userID)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM store_comment_likes WHERE comment_id = $1 AND user_id = $2`, commentID, userID)
		}
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM store_comment_likes WHERE comment_id = $1`, commentID).Scan(&result.LikeCount)
	})
	return result, err
}

func (r *storeCommentRepository) Report(ctx context.Context, storeID, commentID, reporterID, reason string) (model.StoreCommentReport, error) {
	var id *string
	var createdAt *time.Time
	err := r.pool.QueryRow(ctx, `
		WITH target AS (
			SELECT c.public_id AS comment_id, s.public_id AS store_id, c.body,
			       actor.public_id AS reporter_id, NULLIF(btrim(u.full_name), '') AS author_name
			`+commentInteractionTarget+`
		), saved AS (
			INSERT INTO store_comment_reports (comment_id, store_public_id, reporter_id, comment_body, reason, author_display_name_snapshot)
			SELECT comment_id, store_id, reporter_id, body, $4, author_name FROM target
			ON CONFLICT (comment_id, reporter_id) DO NOTHING
			RETURNING public_id, created_at
		)
		SELECT saved.public_id::text, saved.created_at FROM target LEFT JOIN saved ON true`,
		storeID, commentID, reporterID, reason).Scan(&id, &createdAt)
	if err != nil {
		return model.StoreCommentReport{}, commentInteractionError(err)
	}
	if id == nil {
		return model.StoreCommentReport{}, repository.ErrStoreCommentReportExists
	}
	return model.StoreCommentReport{ID: *id, CreatedAt: *createdAt}, nil
}

func (r *storeCommentRepository) Reply(ctx context.Context, storeID, commentID, vendorID, body string) (model.StoreCommentReply, error) {
	var reply model.StoreCommentReply
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var ownsStore bool
		err := tx.QueryRow(ctx, `SELECT v.owner_user_id = actor.id`+commentInteractionTarget+
			` FOR SHARE OF s, v, actor FOR KEY SHARE OF c`, storeID, commentID, vendorID).Scan(&ownsStore)
		if err != nil {
			return commentInteractionError(err)
		}
		if !ownsStore {
			return repository.ErrStoreCommentReplyForbidden
		}
		return tx.QueryRow(ctx, `
			INSERT INTO store_comment_replies (comment_id, body) VALUES ($1, $2)
			ON CONFLICT (comment_id) DO UPDATE SET body = EXCLUDED.body
			RETURNING body, created_at, updated_at`, commentID, body).
			Scan(&reply.Body, &reply.CreatedAt, &reply.UpdatedAt)
	})
	return reply, err
}

func commentInteractionError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.ErrStoreCommentNotFound
	}
	return err
}
