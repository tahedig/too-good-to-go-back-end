package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/pkg/security"
)

type storeReviewService struct {
	repo repository.StoreReviewRepository
}

func NewStoreReviewService(repo repository.StoreReviewRepository) serviceinterface.StoreReviewService {
	return &storeReviewService{repo: repo}
}

func (s *storeReviewService) List(ctx context.Context, storeID string, page int32, limit int) (model.StoreReviewPage, error) {
	if !security.IsID(storeID) {
		return model.StoreReviewPage{}, exception.NewBadRequest("store ID must be a UUID", nil)
	}
	if page < 1 || limit < 1 || limit > 50 {
		return model.StoreReviewPage{}, exception.NewBadRequest("page must be positive and limit must be between 1 and 50", nil)
	}
	result, err := s.repo.List(ctx, storeID, limit, (int64(page)-1)*int64(limit))
	if errors.Is(err, repository.ErrStoreReviewNotFound) {
		return model.StoreReviewPage{}, exception.NewNotFound("store not found")
	}
	return result, err
}

func (s *storeReviewService) ListForAdmin(ctx context.Context, storeID string, page int32, limit int) (model.StoreReviewPage, error) {
	if !security.IsID(storeID) {
		return model.StoreReviewPage{}, exception.NewBadRequest("store ID must be a UUID", nil)
	}
	if page < 1 || limit < 1 || limit > 50 {
		return model.StoreReviewPage{}, exception.NewBadRequest("page must be positive and limit must be between 1 and 50", nil)
	}
	result, err := s.repo.ListForAdmin(ctx, storeID, limit, (int64(page)-1)*int64(limit))
	if errors.Is(err, repository.ErrStoreReviewNotFound) {
		return model.StoreReviewPage{}, exception.NewNotFound("store not found")
	}
	return result, err
}

func (s *storeReviewService) Get(ctx context.Context, orderID, customerID string) (model.StoreReview, error) {
	if err := validateReviewOrderID(orderID); err != nil {
		return model.StoreReview{}, err
	}
	review, err := s.repo.Get(ctx, orderID, customerID)
	return review, storeReviewError(err)
}

func (s *storeReviewService) Create(ctx context.Context, orderID, customerID string, rating int16, body string) (model.StoreReview, error) {
	if err := validateReviewOrderID(orderID); err != nil {
		return model.StoreReview{}, err
	}
	if err := validateReviewRating(rating); err != nil {
		return model.StoreReview{}, err
	}
	body, err := validateReviewBody(body)
	if err != nil {
		return model.StoreReview{}, err
	}
	review, err := s.repo.Create(ctx, orderID, customerID, rating, body)
	return review, storeReviewError(err)
}

func (s *storeReviewService) Update(ctx context.Context, orderID, customerID string, update model.StoreReviewUpdate) (model.StoreReview, error) {
	if err := validateReviewOrderID(orderID); err != nil {
		return model.StoreReview{}, err
	}
	if update.Rating == nil && update.Body == nil {
		return model.StoreReview{}, exception.NewBadRequest("provide a rating or body to update", nil)
	}
	if update.Rating != nil {
		if err := validateReviewRating(*update.Rating); err != nil {
			return model.StoreReview{}, err
		}
	}
	if update.Body != nil {
		body, err := validateReviewBody(*update.Body)
		if err != nil {
			return model.StoreReview{}, err
		}
		update.Body = &body
	}
	review, err := s.repo.Update(ctx, orderID, customerID, update)
	return review, storeReviewError(err)
}

func (s *storeReviewService) Delete(ctx context.Context, orderID, customerID string) error {
	if err := validateReviewOrderID(orderID); err != nil {
		return err
	}
	return storeReviewError(s.repo.Delete(ctx, orderID, customerID))
}

func validateReviewOrderID(id string) error {
	if !security.IsID(id) {
		return exception.NewBadRequest("order ID must be a UUID", nil)
	}
	return nil
}

func validateReviewRating(rating int16) error {
	if rating < 1 || rating > 5 {
		return exception.NewBadRequest("rating must be an integer between 1 and 5", nil)
	}
	return nil
}

func validateReviewBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if utf8.RuneCountInString(body) > 2000 || strings.ContainsRune(body, 0) {
		return "", exception.NewBadRequest("review text must contain at most 2000 characters and no NUL characters", nil)
	}
	return body, nil
}

func storeReviewError(err error) error {
	switch {
	case errors.Is(err, repository.ErrStoreReviewNotFound):
		return exception.NewNotFound("order or review not found")
	case errors.Is(err, repository.ErrStoreReviewExists):
		return exception.NewConflict("order already has a review")
	case errors.Is(err, repository.ErrReviewOrderOpen):
		return exception.NewConflict("only completed orders can be reviewed")
	default:
		return err
	}
}
