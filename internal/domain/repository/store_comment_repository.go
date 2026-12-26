package repository

import (
	"context"
	"errors"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

var (
	ErrStoreCommentNotFound       = errors.New("store or comment not found")
	ErrStoreCommentReportExists   = errors.New("comment already reported")
	ErrStoreCommentReplyForbidden = errors.New("only the store owner can reply")
)

type StoreCommentRepository interface {
	List(ctx context.Context, storeID, viewerID string, limit int, offset int64) (model.StoreCommentPage, error)
	Get(ctx context.Context, storeID, commentID, viewerID string) (model.StoreComment, error)
	Create(ctx context.Context, storeID, authorID, body string) (model.StoreComment, error)
	Update(ctx context.Context, storeID, commentID, authorID, body string) (model.StoreComment, error)
	Delete(ctx context.Context, storeID, commentID, authorID string) error
	SetLike(ctx context.Context, storeID, commentID, viewerID string, liked bool) (model.StoreCommentLike, error)
	Report(ctx context.Context, storeID, commentID, reporterID, reason string) (model.StoreCommentReport, error)
	Reply(ctx context.Context, storeID, commentID, vendorID, body string) (model.StoreCommentReply, error)
}
