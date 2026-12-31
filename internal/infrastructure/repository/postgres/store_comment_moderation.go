package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

const storeCommentReportColumns = `
	rep.public_id::text,
	rep.store_public_id::text,
	COALESCE(s.name, ''),
	rep.comment_id::text,
	rep.comment_body,
	COALESCE(rep.author_display_name_snapshot, NULLIF(btrim(author.full_name), '')),
	NULLIF(btrim(reporter.full_name), ''),
	rep.reason,
	rep.status,
	rep.review_note,
	rep.created_at,
	rep.reviewed_at,
	rep.delete_comment,
	c.public_id IS NULL`

const storeCommentReportJoins = `
	FROM store_comment_reports rep
	LEFT JOIN stores s ON s.public_id = rep.store_public_id
	LEFT JOIN store_comments c ON c.public_id = rep.comment_id
	LEFT JOIN users author ON author.id = c.author_id
	LEFT JOIN users reporter ON reporter.public_id = rep.reporter_id`

func (r *storeCommentRepository) ListReportsForOwner(ctx context.Context, storeID, vendorUserID, status string, limit int, offset int64) (model.StoreCommentReportPage, error) {
	var page model.StoreCommentReportPage
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var ownsStore bool
		err := tx.QueryRow(ctx, `
			SELECT v.owner_user_id = actor.id
			FROM stores s
			JOIN vendors v ON v.id = s.vendor_id
			JOIN users actor ON actor.public_id = $2 AND actor.status = 'active' AND actor.deleted_at IS NULL
			WHERE s.public_id = $1 AND s.deleted_at IS NULL`,
			storeID, vendorUserID).Scan(&ownsStore)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.ErrStoreCommentNotFound
		}
		if err != nil {
			return err
		}
		if !ownsStore {
			return repository.ErrStoreCommentReplyForbidden
		}

		if err := tx.QueryRow(ctx, `
			SELECT count(*)
			FROM store_comment_reports rep
			WHERE rep.store_public_id = $1 AND ($2 = '' OR rep.status = $2)`,
			storeID, status).Scan(&page.TotalCount); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT `+storeCommentReportColumns+storeCommentReportJoins+`
			WHERE rep.store_public_id = $1 AND ($2 = '' OR rep.status = $2)
			ORDER BY rep.created_at DESC, rep.public_id DESC
			LIMIT $3 OFFSET $4`, storeID, status, limit, offset)
		if err != nil {
			return err
		}
		page.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.StoreCommentReportItem, error) {
			return scanStoreCommentReportItem(row)
		})
		return err
	})
	return page, err
}

func (r *storeCommentRepository) ListReportsForAdmin(ctx context.Context, storeID, status string, limit int, offset int64) (model.StoreCommentReportPage, error) {
	var page model.StoreCommentReportPage
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT count(*)
			FROM store_comment_reports rep
			WHERE ($1 = '' OR rep.store_public_id = $1::uuid)
			  AND ($2 = '' OR rep.status = $2)`, storeID, status).Scan(&page.TotalCount); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT `+storeCommentReportColumns+storeCommentReportJoins+`
			WHERE ($1 = '' OR rep.store_public_id = $1::uuid)
			  AND ($2 = '' OR rep.status = $2)
			ORDER BY rep.created_at DESC, rep.public_id DESC
			LIMIT $3 OFFSET $4`, storeID, status, limit, offset)
		if err != nil {
			return err
		}
		page.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.StoreCommentReportItem, error) {
			return scanStoreCommentReportItem(row)
		})
		return err
	})
	return page, err
}

func (r *storeCommentRepository) ReviewReport(ctx context.Context, reportID, adminUserID, status, reviewNote string, deleteComment bool) (model.StoreCommentReportItem, error) {
	var item model.StoreCommentReportItem
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// All decisions for one comment take the comment lock before the report
		// lock, so two admins handling different reports cannot deadlock deletion.
		var commentID string
		err := tx.QueryRow(ctx, `SELECT comment_id::text FROM store_comment_reports
			WHERE public_id = $1`, reportID).Scan(&commentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.ErrStoreCommentReportNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `SELECT public_id FROM store_comments WHERE public_id = $1 FOR UPDATE`, commentID)
		if err != nil {
			return err
		}
		var currentStatus string
		err = tx.QueryRow(ctx, `
			SELECT status FROM store_comment_reports
			WHERE public_id = $1 FOR UPDATE`, reportID).Scan(&currentStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.ErrStoreCommentReportNotFound
		}
		if err != nil {
			return err
		}
		if currentStatus != "pending" {
			return repository.ErrStoreCommentReportAlreadyReview
		}

		var adminID int64
		if err := tx.QueryRow(ctx, `
			SELECT id FROM users
			WHERE public_id = $1 AND status = 'active' AND deleted_at IS NULL`, adminUserID).Scan(&adminID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE store_comment_reports
			SET status = $2, review_note = $3, reviewed_by = $4, reviewed_at = now(), delete_comment = $5
			WHERE public_id = $1`, reportID, status, reviewNote, adminID, deleteComment); err != nil {
			return err
		}
		if deleteComment {
			if _, err := tx.Exec(ctx, `DELETE FROM store_comments WHERE public_id = $1`, commentID); err != nil {
				return err
			}
		}

		item, err = scanStoreCommentReportItem(tx.QueryRow(ctx, `
			SELECT `+storeCommentReportColumns+storeCommentReportJoins+`
			WHERE rep.public_id = $1`, reportID))
		return err
	})
	return item, err
}

func scanStoreCommentReportItem(row pgx.Row) (model.StoreCommentReportItem, error) {
	var item model.StoreCommentReportItem
	err := row.Scan(
		&item.ID,
		&item.StoreID,
		&item.StoreName,
		&item.CommentID,
		&item.CommentBody,
		&item.CommentAuthorDisplayName,
		&item.ReporterDisplayName,
		&item.Reason,
		&item.Status,
		&item.ReviewNote,
		&item.CreatedAt,
		&item.ReviewedAt,
		&item.DeleteComment,
		&item.CommentDeleted,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.StoreCommentReportItem{}, repository.ErrStoreCommentReportNotFound
	}
	return item, err
}
