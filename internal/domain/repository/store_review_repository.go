package repository

import (
	"context"
	"errors"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

var (
	ErrStoreReviewNotFound = errors.New("store, order or review not found")
	ErrStoreReviewExists   = errors.New("order already has a review")
	ErrReviewOrderOpen     = errors.New("order is not completed")
)

type StoreReviewRepository interface {
	List(ctx context.Context, storeID string, limit int, offset int64) (model.StoreReviewPage, error)
	ListForAdmin(ctx context.Context, storeID string, limit int, offset int64) (model.StoreReviewPage, error)
	Get(ctx context.Context, orderID, customerID string) (model.StoreReview, error)
	Create(ctx context.Context, orderID, customerID string, rating int16, body string) (model.StoreReview, error)
	Update(ctx context.Context, orderID, customerID string, update model.StoreReviewUpdate) (model.StoreReview, error)
	Delete(ctx context.Context, orderID, customerID string) error
}
