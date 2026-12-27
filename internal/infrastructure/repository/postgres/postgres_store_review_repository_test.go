package postgres

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

func TestPostgresRepairStoreReviewsMigration(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewStoreReviewRepository(f.pool)

	// Simulate staging after later migrations ran without creating store_reviews.
	if _, err := f.pool.Exec(ctx, "DROP TABLE store_reviews"); err != nil {
		t.Fatal(err)
	}
	if err := VerifySchema(ctx, f.pool); !errors.Is(err, ErrSchemaMissing) {
		t.Fatalf("missing reviews table: got %v, want %v", err, ErrSchemaMissing)
	}

	apply := func(direction string) {
		t.Helper()
		path := filepath.Join("..", "..", "..", "..", "migrations", "000027_repair_store_reviews."+direction+".sql")
		sql, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("repair migration %s: %v", direction, err)
		}
	}

	apply("up")
	if err := VerifySchema(ctx, f.pool); err != nil {
		t.Fatalf("verify repaired schema: %v", err)
	}
	page, err := repo.List(ctx, f.storePublicID, 20, 0)
	if err != nil || len(page.Items) != 0 || page.RatingCount != 0 {
		t.Fatalf("unexpected empty review page: %+v, %v", page, err)
	}

	_, orderID := f.order(f.customerID, f.storeID, "completed", 10000, time.Now())
	review, err := repo.Create(ctx, orderID, f.customerPublicID, 5, "Restored reviews work")
	if err != nil {
		t.Fatalf("create a review after repair: %v", err)
	}
	apply("down")
	apply("up")

	got, err := repo.Get(ctx, orderID, f.customerPublicID)
	if err != nil || got != review {
		t.Fatalf("review was not preserved: got %+v, %v, want %+v", got, err, review)
	}
}

func TestPostgresStoreReviews(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewStoreReviewRepository(f.pool)

	assertErr := func(got, want error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := f.pool.Exec(ctx, sql, args...)
		assertErr(err, nil)
	}

	otherID, otherPublicID := f.user("customer", "other")
	now := time.Now()
	_, open := f.order(f.customerID, f.storeID, "paid", 10000, now)
	_, completed := f.order(f.customerID, f.storeID, "completed", 10000, now)
	secondID, second := f.order(otherID, f.storeID, "completed", 10000, now)

	_, err := repo.Create(ctx, open, f.customerPublicID, 5, "")
	assertErr(err, repository.ErrReviewOrderOpen)
	_, err = repo.Create(ctx, completed, otherPublicID, 5, "")
	assertErr(err, repository.ErrStoreReviewNotFound)

	// Competing submissions for the same order produce exactly one review.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := repo.Create(ctx, completed, f.customerPublicID, 5, "عالی")
			results <- err
		}()
	}
	err1, err2 := <-results, <-results
	if err1 == nil {
		assertErr(err2, repository.ErrStoreReviewExists)
	} else {
		assertErr(err1, repository.ErrStoreReviewExists)
		assertErr(err2, nil)
	}

	first, err := repo.Get(ctx, completed, f.customerPublicID)
	assertErr(err, nil)
	if first.Rating != 5 || first.Body != "عالی" || first.ID == "" {
		t.Fatalf("unexpected review: %+v", first)
	}
	_, err = repo.Get(ctx, completed, otherPublicID)
	assertErr(err, repository.ErrStoreReviewNotFound)
	foreignRating := int16(1)
	_, err = repo.Update(ctx, completed, otherPublicID, model.StoreReviewUpdate{Rating: &foreignRating})
	assertErr(err, repository.ErrStoreReviewNotFound)
	assertErr(repo.Delete(ctx, completed, otherPublicID), repository.ErrStoreReviewNotFound)

	third, err := repo.Create(ctx, second, otherPublicID, 3, "")
	assertErr(err, nil)
	page, err := repo.List(ctx, f.storePublicID, 1, 0)
	assertErr(err, nil)
	if page.RatingAvg != 4 || page.RatingCount != 2 || len(page.Items) != 1 || page.Items[0].ID != third.ID {
		t.Fatalf("unexpected first page: %+v", page)
	}
	page, err = repo.List(ctx, f.storePublicID, 1, 1)
	assertErr(err, nil)
	if len(page.Items) != 1 || page.Items[0].ID != first.ID {
		t.Fatalf("unexpected second page: %+v", page)
	}

	editedRating := int16(4)
	updated, err := repo.Update(ctx, completed, f.customerPublicID, model.StoreReviewUpdate{Rating: &editedRating})
	assertErr(err, nil)
	if updated.Rating != 4 || updated.Body != first.Body || !updated.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("unexpected patch result: %+v", updated)
	}
	page, err = repo.List(ctx, f.storePublicID, 20, 0)
	assertErr(err, nil)
	if page.RatingAvg != 3.5 || page.RatingCount != 2 {
		t.Fatalf("stale summary after editing: %+v", page)
	}

	exec("UPDATE stores SET status='suspended' WHERE id=$1", f.storeID)
	_, err = repo.List(ctx, f.storePublicID, 20, 0)
	assertErr(err, repository.ErrStoreReviewNotFound)
	assertErr(repo.Delete(ctx, completed, f.customerPublicID), nil)
	exec("DELETE FROM orders WHERE id = $1", secondID)
	exec("UPDATE stores SET status='approved' WHERE id=$1", f.storeID)
	page, err = repo.List(ctx, f.storePublicID, 20, 0)
	assertErr(err, nil)
	if page.RatingAvg != 0 || page.RatingCount != 0 || len(page.Items) != 0 {
		t.Fatalf("nonempty page after deletion: %+v", page)
	}
}
