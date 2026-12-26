package service

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type statefulFavoritesRepo struct {
	repository.CatalogueRepository
	offers    map[string]model.CatalogueOffer
	favorites map[string]map[string]bool
	addErr    error
	removeErr error
	listErr   error
	lastQuery model.CatalogueFavoritesSearch
}

func newStatefulFavoritesRepo(offers ...model.CatalogueOffer) *statefulFavoritesRepo {
	m := make(map[string]model.CatalogueOffer, len(offers))
	for _, o := range offers {
		m[o.PublicID] = o
	}
	return &statefulFavoritesRepo{
		offers:    m,
		favorites: make(map[string]map[string]bool),
	}
}

func (r *statefulFavoritesRepo) AddFavorite(_ context.Context, userPublicID, offerPublicID string) (bool, error) {
	if r.addErr != nil {
		return false, r.addErr
	}
	if _, ok := r.offers[offerPublicID]; !ok {
		return false, nil
	}
	if r.favorites[userPublicID] == nil {
		r.favorites[userPublicID] = make(map[string]bool)
	}
	r.favorites[userPublicID][offerPublicID] = true
	return true, nil
}

func (r *statefulFavoritesRepo) RemoveFavorite(_ context.Context, userPublicID, offerPublicID string) error {
	if r.removeErr != nil {
		return r.removeErr
	}
	if userFavs := r.favorites[userPublicID]; userFavs != nil {
		delete(userFavs, offerPublicID)
	}
	return nil
}

func (r *statefulFavoritesRepo) Favorites(_ context.Context, search model.CatalogueFavoritesSearch) ([]model.CatalogueOffer, error) {
	r.lastQuery = search
	if r.listErr != nil {
		return nil, r.listErr
	}
	userFavs := r.favorites[search.UserPublicID]
	rows := make([]model.CatalogueOffer, 0, len(userFavs))
	for offerID := range userFavs {
		o := r.offers[offerID]
		o.IsFavorite = true
		if search.Cursor != nil {
			if o.SortKey > search.Cursor.K1 || (o.SortKey == search.Cursor.K1 && o.ID >= search.Cursor.ID) {
				continue
			}
		}
		rows = append(rows, o)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SortKey != rows[j].SortKey {
			return rows[i].SortKey > rows[j].SortKey
		}
		return rows[i].ID > rows[j].ID
	})
	if search.Limit > 0 && len(rows) > search.Limit {
		rows = rows[:search.Limit]
	}
	return rows, nil
}

func sampleFavOffer(id int64, sortKey int64, publicID, title string, price int64, dist *int64) model.CatalogueOffer {
	ps := time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC)
	return model.CatalogueOffer{
		ID:                id,
		SortKey:           sortKey,
		PublicID:          publicID,
		Title:             title,
		Price:             price,
		OriginalPrice:     price * 2,
		DiscountPercent:   50,
		Currency:          "تومان",
		QuantityAvailable: 4,
		PickupStart:       ps,
		PickupEnd:         ps.Add(time.Hour),
		CategorySlug:      "bakery",
		StorePublicID:     "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		StoreName:         "نانوایی بهار",
		DistanceM:         dist,
	}
}

func TestFavoritesAddDuplicateAndRemove(t *testing.T) {
	ctx := context.Background()
	offer1 := "11111111-1111-4111-8111-111111111111"
	offer2 := "22222222-2222-4222-8222-222222222222"
	missing := "33333333-3333-4333-8333-333333333333"
	customerA := "aaaa0000-0000-4000-8000-000000000001"
	dist := int64(450)

	repo := newStatefulFavoritesRepo(
		sampleFavOffer(1, 200, offer1, "بسته نان", 40000, &dist),
		sampleFavOffer(2, 100, offer2, "بسته شیرینی", 60000, nil),
	)
	svc := NewCatalogueService(repo)

	// Add with uppercase + whitespace normalizes to lowercase UUID.
	res, err := svc.AddFavorite(ctx, customerA, "  "+strings.ToUpper(offer1)+"  ")
	if err != nil {
		t.Fatalf("AddFavorite failed: %v", err)
	}
	if res.OfferID != offer1 || !res.IsFavorite {
		t.Fatalf("unexpected AddFavorite response: %+v", res)
	}

	// Adding the same offer again is idempotent (no duplicate entry).
	if _, err := svc.AddFavorite(ctx, customerA, offer1); err != nil {
		t.Fatalf("duplicate AddFavorite failed: %v", err)
	}
	list, err := svc.ListFavorites(ctx, customerA, dto.FavoritesQuery{})
	if err != nil {
		t.Fatalf("ListFavorites failed: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != offer1 || !list.Items[0].IsFavorite {
		t.Fatalf("expected 1 unique favorite, got %+v", list.Items)
	}

	// Missing offer returns 404; invalid UUID returns 400.
	_, err = svc.AddFavorite(ctx, customerA, missing)
	if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusNotFound {
		t.Fatalf("missing offer: want 404, got %v", err)
	}
	_, err = svc.AddFavorite(ctx, customerA, "not-a-uuid")
	if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
		t.Fatalf("invalid offer UUID: want 400, got %v", err)
	}

	// Removing existing favorite removes it; removing again is idempotent.
	if err := svc.RemoveFavorite(ctx, customerA, offer1); err != nil {
		t.Fatalf("RemoveFavorite failed: %v", err)
	}
	if err := svc.RemoveFavorite(ctx, customerA, offer1); err != nil {
		t.Fatalf("idempotent RemoveFavorite failed: %v", err)
	}
	list, err = svc.ListFavorites(ctx, customerA, dto.FavoritesQuery{})
	if err != nil {
		t.Fatalf("ListFavorites after remove failed: %v", err)
	}
	if list.Items == nil || len(list.Items) != 0 || list.HasMore || list.NextCursor != nil {
		t.Fatalf("expected empty non-nil list after remove, got %+v", list)
	}

	// Invalid UUID on remove returns 400.
	if err := svc.RemoveFavorite(ctx, customerA, "bad-id"); err == nil {
		t.Fatal("expected 400 for invalid UUID on remove")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
		t.Fatalf("want 400, got %v", err)
	}
}

func TestFavoritesCustomerOwnershipIsolation(t *testing.T) {
	ctx := context.Background()
	offer1 := "11111111-1111-4111-8111-111111111111"
	offer2 := "22222222-2222-4222-8222-222222222222"
	customerA := "aaaa0000-0000-4000-8000-000000000001"
	customerB := "bbbb0000-0000-4000-8000-000000000002"

	repo := newStatefulFavoritesRepo(
		sampleFavOffer(1, 200, offer1, "بسته نان", 40000, nil),
		sampleFavOffer(2, 100, offer2, "بسته شیرینی", 60000, nil),
	)
	svc := NewCatalogueService(repo)

	if _, err := svc.AddFavorite(ctx, customerA, offer1); err != nil {
		t.Fatalf("customerA AddFavorite failed: %v", err)
	}
	if _, err := svc.AddFavorite(ctx, customerB, offer2); err != nil {
		t.Fatalf("customerB AddFavorite failed: %v", err)
	}

	// Customer B removing customer A's favorited offer must not affect customer A.
	if err := svc.RemoveFavorite(ctx, customerB, offer1); err != nil {
		t.Fatalf("customerB RemoveFavorite failed: %v", err)
	}

	listA, err := svc.ListFavorites(ctx, customerA, dto.FavoritesQuery{})
	if err != nil {
		t.Fatalf("customerA ListFavorites failed: %v", err)
	}
	if repo.lastQuery.UserPublicID != customerA {
		t.Errorf("ListFavorites queried %q, want %q", repo.lastQuery.UserPublicID, customerA)
	}
	if len(listA.Items) != 1 || listA.Items[0].ID != offer1 {
		t.Fatalf("customerA favorites corrupted: %+v", listA.Items)
	}

	listB, err := svc.ListFavorites(ctx, customerB, dto.FavoritesQuery{})
	if err != nil {
		t.Fatalf("customerB ListFavorites failed: %v", err)
	}
	if len(listB.Items) != 1 || listB.Items[0].ID != offer2 {
		t.Fatalf("customerB favorites corrupted: %+v", listB.Items)
	}
}

func TestFavoritesPaginationValidationAndErrors(t *testing.T) {
	ctx := context.Background()
	offer1 := "11111111-1111-4111-8111-111111111111"
	offer2 := "22222222-2222-4222-8222-222222222222"
	customer := "aaaa0000-0000-4000-8000-000000000001"

	repo := newStatefulFavoritesRepo(
		sampleFavOffer(1, 200, offer1, "بسته یک", 40000, nil),
		sampleFavOffer(2, 100, offer2, "بسته دو", 50000, nil),
	)
	svc := NewCatalogueService(repo)
	_, _ = svc.AddFavorite(ctx, customer, offer1)
	_, _ = svc.AddFavorite(ctx, customer, offer2)

	// Cursor pagination across 2 pages of size 1.
	limitOne := 1
	limitTooHigh := 500
	page1, err := svc.ListFavorites(ctx, customer, dto.FavoritesQuery{Limit: &limitOne})
	if err != nil {
		t.Fatalf("page1 failed: %v", err)
	}
	if len(page1.Items) != 1 || page1.Items[0].ID != offer1 || !page1.HasMore || page1.NextCursor == nil {
		t.Fatalf("unexpected page1: %+v", page1)
	}
	page2, err := svc.ListFavorites(ctx, customer, dto.FavoritesQuery{Limit: &limitOne, Cursor: *page1.NextCursor})
	if err != nil {
		t.Fatalf("page2 failed: %v", err)
	}
	if len(page2.Items) != 1 || page2.Items[0].ID != offer2 || page2.HasMore || page2.NextCursor != nil {
		t.Fatalf("unexpected page2: %+v", page2)
	}

	// Validation errors -> 400.
	latOnly := 35.7
	badLat := 95.0
	goodLng := 51.4
	wrongScopeCursor := *encodeCatCursor("offers", 100, 0, 1)
	badQueries := []struct {
		name string
		q    dto.FavoritesQuery
	}{
		{"lat without lng", dto.FavoritesQuery{Lat: &latOnly}},
		{"out of range lat", dto.FavoritesQuery{Lat: &badLat, Lng: &goodLng}},
		{"limit too high", dto.FavoritesQuery{Limit: &limitTooHigh}},
		{"invalid cursor", dto.FavoritesQuery{Cursor: "not-a-cursor"}},
		{"wrong cursor scope", dto.FavoritesQuery{Cursor: wrongScopeCursor}},
	}
	for _, tc := range badQueries {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ListFavorites(ctx, customer, tc.q)
			if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
				t.Fatalf("want 400, got %v", err)
			}
		})
	}

	// Repository errors -> 500.
	repo.addErr = errors.New("db write error")
	if _, err := svc.AddFavorite(ctx, customer, offer1); err == nil {
		t.Fatal("expected 500 on add error")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusInternalServerError {
		t.Fatalf("add error: want 500, got %v", err)
	}
	repo.addErr = nil

	repo.removeErr = errors.New("db delete error")
	if err := svc.RemoveFavorite(ctx, customer, offer1); err == nil {
		t.Fatal("expected 500 on remove error")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusInternalServerError {
		t.Fatalf("remove error: want 500, got %v", err)
	}
	repo.removeErr = nil

	repo.listErr = errors.New("db read error")
	if _, err := svc.ListFavorites(ctx, customer, dto.FavoritesQuery{}); err == nil {
		t.Fatal("expected 500 on list error")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusInternalServerError {
		t.Fatalf("list error: want 500, got %v", err)
	}
}
