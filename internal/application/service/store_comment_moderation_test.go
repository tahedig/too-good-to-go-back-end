package service

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type fakeStoreCommentModerationRepo struct {
	repository.StoreCommentRepository
	lastDelete  bool
	lastStoreID string
	lastStatus  string
	lastNote    string
	reviewItem  model.StoreCommentReportItem
	reviewErr   error
	reportPage  model.StoreCommentReportPage
	reportErr   error
}

func (f *fakeStoreCommentModerationRepo) ListReportsForOwner(_ context.Context, _, _, status string, _ int, _ int64) (model.StoreCommentReportPage, error) {
	f.lastStatus = status
	return f.reportPage, f.reportErr
}

func (f *fakeStoreCommentModerationRepo) ListReportsForAdmin(_ context.Context, storeID, status string, _ int, _ int64) (model.StoreCommentReportPage, error) {
	f.lastStoreID = storeID
	f.lastStatus = status
	return f.reportPage, f.reportErr
}

func (f *fakeStoreCommentModerationRepo) ReviewReport(_ context.Context, _, _, status, reviewNote string, deleteComment bool) (model.StoreCommentReportItem, error) {
	f.lastStatus = status
	f.lastNote = reviewNote
	f.lastDelete = deleteComment
	return f.reviewItem, f.reviewErr
}

func TestStoreCommentModerationService(t *testing.T) {
	storeID := "11111111-1111-4111-8111-111111111111"
	reportID := "22222222-2222-4222-8222-222222222222"

	t.Run("filter status validation for admin and owner", func(t *testing.T) {
		repo := &fakeStoreCommentModerationRepo{}
		svc := NewStoreCommentService(repo)

		for _, status := range []string{"", "pending", "reviewed", "rejected", " PENDING "} {
			if _, err := svc.ListReportsForAdmin(context.Background(), storeID, status, 20, 0); err != nil {
				t.Fatalf("admin status %q failed: %v", status, err)
			}
			if repo.lastStoreID != storeID {
				t.Fatalf("expected storeID %q, got %q", storeID, repo.lastStoreID)
			}
			if _, err := svc.ListReportsForOwner(context.Background(), storeID, "vendor-1", status, 20, 0); err != nil {
				t.Fatalf("owner status %q failed: %v", status, err)
			}
		}

		_, err := svc.ListReportsForAdmin(context.Background(), "not-a-uuid", "pending", 20, 0)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid store_id, got %v", err)
		}

		_, err = svc.ListReportsForAdmin(context.Background(), "", "invalid", 20, 0)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid status, got %v", err)
		}

		repo.reportErr = repository.ErrStoreCommentReplyForbidden
		_, err = svc.ListReportsForOwner(context.Background(), storeID, "other-vendor", "", 20, 0)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusForbidden {
			t.Fatalf("expected 403 for non-owner, got %v", err)
		}
	})

	t.Run("review validation and conflict mapping", func(t *testing.T) {
		repo := &fakeStoreCommentModerationRepo{
			reviewItem: model.StoreCommentReportItem{ID: reportID, Status: "reviewed", ReviewNote: "Checked"},
		}
		svc := NewStoreCommentService(repo)

		_, err := svc.ReviewReport(context.Background(), reportID, "admin-1", "pending", "note", false)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for pending status, got %v", err)
		}
		_, err = svc.ReviewReport(context.Background(), reportID, "admin-1", "reviewed", "   ", false)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for blank note, got %v", err)
		}
		_, err = svc.ReviewReport(context.Background(), reportID, "admin-1", "reviewed", strings.Repeat("a", 2001), false)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for too-long note, got %v", err)
		}

		got, err := svc.ReviewReport(context.Background(), reportID, "admin-1", "reviewed", "  Checked  ", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Status != "reviewed" || repo.lastNote != "Checked" {
			t.Fatalf("unexpected result: got=%+v note=%q", got, repo.lastNote)
		}

		_, err = svc.ReviewReport(context.Background(), reportID, "admin-1", "rejected", "Rejected", true)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for deleting a rejected report, got %v", err)
		}
		_, err = svc.ReviewReport(context.Background(), reportID, "admin-1", "reviewed", "Remove abuse", true)
		if err != nil || !repo.lastDelete {
			t.Fatalf("deletion action was not forwarded: %v", err)
		}

		repo.reviewErr = repository.ErrStoreCommentReportAlreadyReview
		_, err = svc.ReviewReport(context.Background(), reportID, "admin-2", "rejected", "Duplicate review", false)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusConflict {
			t.Fatalf("expected 409 for already reviewed, got %v", err)
		}

		repo.reviewErr = repository.ErrStoreCommentReportNotFound
		_, err = svc.ReviewReport(context.Background(), reportID, "admin-2", "rejected", "Missing report", false)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusNotFound {
			t.Fatalf("expected 404 for missing report, got %v", err)
		}
	})
}
