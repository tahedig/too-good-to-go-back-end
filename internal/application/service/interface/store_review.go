package serviceinterface

import (
	"context"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type StoreReviewService interface {
	List(ctx context.Context, storeID string, page int32, limit int) (model.StoreReviewPage, error)
	ListForAdmin(ctx context.Context, storeID string, page int32, limit int) (model.StoreReviewPage, error)
	Get(ctx context.Context, orderID, customerID string) (model.StoreReview, error)
	Create(ctx context.Context, orderID, customerID string, rating int16, body string) (model.StoreReview, error)
	Update(ctx context.Context, orderID, customerID string, update model.StoreReviewUpdate) (model.StoreReview, error)
	Delete(ctx context.Context, orderID, customerID string) error
}
