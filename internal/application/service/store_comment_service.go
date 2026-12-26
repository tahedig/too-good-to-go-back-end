package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type storeCommentService struct {
	repo repository.StoreCommentRepository
}

func NewStoreCommentService(repo repository.StoreCommentRepository) serviceinterface.StoreCommentService {
	return &storeCommentService{repo: repo}
}

func (s *storeCommentService) List(ctx context.Context, storeID, viewerID string, limit int, offset int64) (model.StoreCommentPage, error) {
	if err := validateCommentID("store", storeID); err != nil {
		return model.StoreCommentPage{}, err
	}
	page, err := s.repo.List(ctx, storeID, viewerID, limit, offset)
	return page, storeCommentError(err)
}

func (s *storeCommentService) Get(ctx context.Context, storeID, commentID, viewerID string) (model.StoreComment, error) {
	if err := validateCommentIDs(storeID, commentID); err != nil {
		return model.StoreComment{}, err
	}
	comment, err := s.repo.Get(ctx, storeID, commentID, viewerID)
	return comment, storeCommentError(err)
}

func (s *storeCommentService) Create(ctx context.Context, storeID, authorID, body string) (model.StoreComment, error) {
	if err := validateCommentID("store", storeID); err != nil {
		return model.StoreComment{}, err
	}
	body, err := validateCommentBody(body)
	if err != nil {
		return model.StoreComment{}, err
	}
	comment, err := s.repo.Create(ctx, storeID, authorID, body)
	return comment, storeCommentError(err)
}

func (s *storeCommentService) Update(ctx context.Context, storeID, commentID, authorID, body string) (model.StoreComment, error) {
	if err := validateCommentIDs(storeID, commentID); err != nil {
		return model.StoreComment{}, err
	}
	body, err := validateCommentBody(body)
	if err != nil {
		return model.StoreComment{}, err
	}
	comment, err := s.repo.Update(ctx, storeID, commentID, authorID, body)
	return comment, storeCommentError(err)
}

func (s *storeCommentService) Delete(ctx context.Context, storeID, commentID, authorID string) error {
	if err := validateCommentIDs(storeID, commentID); err != nil {
		return err
	}
	return storeCommentError(s.repo.Delete(ctx, storeID, commentID, authorID))
}

func (s *storeCommentService) SetLike(ctx context.Context, storeID, commentID, viewerID string, liked bool) (model.StoreCommentLike, error) {
	if err := validateCommentIDs(storeID, commentID); err != nil {
		return model.StoreCommentLike{}, err
	}
	result, err := s.repo.SetLike(ctx, storeID, commentID, viewerID, liked)
	return result, storeCommentError(err)
}

func (s *storeCommentService) Report(ctx context.Context, storeID, commentID, reporterID, reason string) (model.StoreCommentReport, error) {
	if err := validateCommentIDs(storeID, commentID); err != nil {
		return model.StoreCommentReport{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || strings.ContainsRune(reason, 0) {
		return model.StoreCommentReport{}, exception.NewBadRequest("report reason must contain 1 to 500 characters and no NUL characters", nil)
	}
	report, err := s.repo.Report(ctx, storeID, commentID, reporterID, reason)
	return report, storeCommentError(err)
}

func (s *storeCommentService) Reply(ctx context.Context, storeID, commentID, vendorID, body string) (model.StoreCommentReply, error) {
	if err := validateCommentIDs(storeID, commentID); err != nil {
		return model.StoreCommentReply{}, err
	}
	body, err := validateCommentBody(body)
	if err != nil {
		return model.StoreCommentReply{}, err
	}
	reply, err := s.repo.Reply(ctx, storeID, commentID, vendorID, body)
	return reply, storeCommentError(err)
}

func validateCommentIDs(storeID, commentID string) error {
	if err := validateCommentID("store", storeID); err != nil {
		return err
	}
	return validateCommentID("comment", commentID)
}

func validateCommentID(resource, id string) error {
	if len(id) != 36 || uuid.Validate(id) != nil {
		return exception.NewBadRequest(resource+" ID must be a UUID", nil)
	}
	return nil
}

func validateCommentBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 2000 || strings.ContainsRune(body, 0) {
		return "", exception.NewBadRequest("comment body must contain 1 to 2000 characters and no NUL characters", nil)
	}
	return body, nil
}

func storeCommentError(err error) error {
	switch {
	case errors.Is(err, repository.ErrStoreCommentNotFound):
		return exception.NewNotFound("store or comment not found")
	case errors.Is(err, repository.ErrStoreCommentReportExists):
		return exception.NewConflict("you have already reported this comment")
	case errors.Is(err, repository.ErrStoreCommentReplyForbidden):
		return exception.NewForbidden("only the store owner can reply to this comment")
	default:
		return err
	}
}
