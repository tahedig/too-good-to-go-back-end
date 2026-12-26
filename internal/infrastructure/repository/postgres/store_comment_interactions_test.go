package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

func TestPostgresStoreCommentInteractions(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewStoreCommentRepository(f.pool)
	check := func(err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	}

	var owner string
	check(f.pool.QueryRow(ctx, `
		SELECT u.public_id::text FROM vendors v JOIN users u ON u.id = v.owner_user_id WHERE v.id = $1`,
		f.vendorID).Scan(&owner), nil)
	_, stranger := f.user("vendor_owner", "Another vendor")
	_, otherStore := f.store(f.vendorID, "Another store", "comment-test-store", 1)
	comment, err := repo.Create(ctx, f.storePublicID, f.customerPublicID, "Original body")
	check(err, nil)
	if comment.AuthorDisplayName == nil || *comment.AuthorDisplayName != "مشتری" || comment.Reply != nil {
		t.Fatalf("unexpected comment: %+v", comment)
	}

	_, err = repo.SetLike(ctx, otherStore, comment.ID, owner, true)
	check(err, repository.ErrStoreCommentNotFound)

	// A repeated request from the same account has one effect, even in parallel.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			result, err := repo.SetLike(ctx, f.storePublicID, comment.ID, owner, true)
			if err == nil && (result.LikeCount != 1 || !result.LikedByViewer) {
				err = errors.New("concurrent likes did not return the same single-like state")
			}
			results <- err
		}()
	}
	check(<-results, nil)
	check(<-results, nil)

	_, err = repo.Reply(ctx, f.storePublicID, comment.ID, stranger, "Other vendor")
	check(err, repository.ErrStoreCommentReplyForbidden)
	initial, err := repo.Reply(ctx, f.storePublicID, comment.ID, owner, "First reply")
	check(err, nil)
	updated, err := repo.Reply(ctx, f.storePublicID, comment.ID, owner, "New reply")
	check(err, nil)
	if !initial.CreatedAt.Equal(updated.CreatedAt) || updated.Body != "New reply" {
		t.Fatalf("reply was not updated in place: %+v", updated)
	}

	page, err := repo.List(ctx, f.storePublicID, owner, 1, 0)
	check(err, nil)
	if page.TotalCount != 1 || len(page.Items) != 1 || !page.Items[0].LikedByViewer ||
		page.Items[0].Reply == nil || page.Items[0].Reply.Body != updated.Body {
		t.Fatalf("unexpected viewer page: %+v", page)
	}
	page, err = repo.List(ctx, f.storePublicID, "", 1, 1)
	check(err, nil)
	if page.TotalCount != 1 || len(page.Items) != 0 {
		t.Fatalf("unexpected count past the end: %+v", page)
	}

	guest, err := repo.Get(ctx, f.storePublicID, comment.ID, "")
	check(err, nil)
	if guest.LikedByViewer || guest.LikeCount != 1 || guest.Reply == nil {
		t.Fatalf("unexpected guest detail: %+v", guest)
	}

	for range 2 {
		result, err := repo.SetLike(ctx, f.storePublicID, comment.ID, owner, false)
		check(err, nil)
		if result.LikeCount != 0 || result.LikedByViewer {
			t.Fatalf("unexpected unlike result: %+v", result)
		}
	}

	report, err := repo.Report(ctx, f.storePublicID, comment.ID, owner, "Original report")
	check(err, nil)
	_, err = repo.Report(ctx, f.storePublicID, comment.ID, owner, "Duplicate")
	check(err, repository.ErrStoreCommentReportExists)
	_, err = repo.Report(ctx, f.storePublicID, comment.ID, f.customerPublicID, "Different account")
	check(err, nil)
	edited, err := repo.Update(ctx, f.storePublicID, comment.ID, f.customerPublicID, "Edited comment")
	check(err, nil)
	if edited.Body != "Edited comment" || edited.Reply == nil || edited.Reply.Body != updated.Body {
		t.Fatalf("comment edit lost its reply: %+v", edited)
	}

	check(repo.Delete(ctx, f.storePublicID, comment.ID, f.customerPublicID), nil)
	var snapshot, reason string
	check(f.pool.QueryRow(ctx, "SELECT comment_body, reason FROM store_comment_reports WHERE public_id = $1",
		report.ID).Scan(&snapshot, &reason), nil)
	if snapshot != "Original body" || reason != "Original report" {
		t.Fatalf("moderation snapshot changed: %q, %q", snapshot, reason)
	}
}
