package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

func TestReviewReportDeletionKeepsHistory(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewStoreCommentRepository(f.pool)
	comment, err := repo.Create(ctx, f.storePublicID, f.customerPublicID, "Reported body")
	if err != nil {
		t.Fatal(err)
	}
	report, err := repo.Report(ctx, f.storePublicID, comment.ID, f.customerPublicID, "Reason")
	if err != nil {
		t.Fatal(err)
	}
	// A failed review cannot delete the comment or partially save its outcome.
	_, err = repo.ReviewReport(ctx, report.ID, "00000000-0000-4000-8000-000000000000", "reviewed", "Remove", true)
	if err == nil {
		t.Fatal("expected invalid reviewer to fail")
	}
	if _, err := repo.Get(ctx, f.storePublicID, comment.ID, ""); err != nil {
		t.Fatalf("failed review removed the comment: %v", err)
	}
	result, err := repo.ReviewReport(ctx, report.ID, f.adminPublicID, "reviewed", "Removed abusive content", true)
	if err != nil {
		t.Fatal(err)
	}
	if !result.DeleteComment || !result.CommentDeleted || result.CommentBody != "Reported body" ||
		result.CommentAuthorDisplayName == nil || result.ReviewedAt == nil {
		t.Fatalf("moderation history was not preserved: %+v", result)
	}
	if _, err := repo.Get(ctx, f.storePublicID, comment.ID, ""); !errors.Is(err, repository.ErrStoreCommentNotFound) {
		t.Fatalf("deleted comment is still visible: %v", err)
	}
	_, err = repo.ReviewReport(ctx, report.ID, f.adminPublicID, "rejected", "Overwrite", false)
	if !errors.Is(err, repository.ErrStoreCommentReportAlreadyReview) {
		t.Fatalf("expected completed report conflict, got %v", err)
	}
}

func TestReviewReportCanKeepComment(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewStoreCommentRepository(f.pool)
	for _, status := range []string{"reviewed", "rejected"} {
		comment, err := repo.Create(ctx, f.storePublicID, f.customerPublicID, "Keep body")
		if err != nil {
			t.Fatal(err)
		}
		report, err := repo.Report(ctx, f.storePublicID, comment.ID, f.customerPublicID, "Reason")
		if err != nil {
			t.Fatal(err)
		}
		result, err := repo.ReviewReport(ctx, report.ID, f.adminPublicID, status, "Checked", false)
		if err != nil || result.DeleteComment || result.CommentDeleted {
			t.Fatalf("keeping a comment failed: result=%+v error=%v", result, err)
		}
		if _, err := repo.Get(ctx, f.storePublicID, comment.ID, ""); err != nil {
			t.Fatalf("keeping a comment made it unavailable: %v", err)
		}
	}
}
