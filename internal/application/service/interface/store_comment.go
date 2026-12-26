package serviceinterface

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type StoreCommentService interface {
	List(ctx context.Context, storeID string, limit int, offset int64) ([]model.StoreComment, error)
	Get(ctx context.Context, storeID, commentID string) (model.StoreComment, error)
	Create(ctx context.Context, storeID, authorID, body string) (model.StoreComment, error)
	Update(ctx context.Context, storeID, commentID, authorID, body string) (model.StoreComment, error)
	Delete(ctx context.Context, storeID, commentID, authorID string) error
}
