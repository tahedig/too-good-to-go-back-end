package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/memory"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/token"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/router"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

const reviewOrderID = "550e8400-e29b-41d4-a716-446655440000"

type storeReviewRouteRepo struct {
	repository.StoreReviewRepository
	customerID string
	orderID    string
	review     model.StoreReview
	listOffset int64
}

func (r *storeReviewRouteRepo) List(_ context.Context, _ string, _ int, offset int64) (model.StoreReviewPage, error) {
	r.listOffset = offset
	return model.StoreReviewPage{RatingAvg: 4.5, RatingCount: 3}, nil
}

func (r *storeReviewRouteRepo) Create(_ context.Context, orderID, customerID string, rating int16, body string) (model.StoreReview, error) {
	r.orderID, r.customerID = orderID, customerID
	r.review = model.StoreReview{ID: "3f2b8f0e-6c1d-4c53-9a43-0d1d5c7a9e11", Rating: rating, Body: body}
	return r.review, nil
}

func (r *storeReviewRouteRepo) Get(_ context.Context, _, customerID string) (model.StoreReview, error) {
	if customerID != r.customerID {
		return model.StoreReview{}, repository.ErrStoreReviewNotFound
	}
	return r.review, nil
}

func (r *storeReviewRouteRepo) Update(_ context.Context, _, customerID string, update model.StoreReviewUpdate) (model.StoreReview, error) {
	if customerID != r.customerID {
		return model.StoreReview{}, repository.ErrStoreReviewNotFound
	}
	if update.Rating != nil {
		r.review.Rating = *update.Rating
	}
	if update.Body != nil {
		r.review.Body = *update.Body
	}
	return r.review, nil
}

func (r *storeReviewRouteRepo) Delete(_ context.Context, _, customerID string) error {
	if customerID != r.customerID {
		return repository.ErrStoreReviewNotFound
	}
	r.review = model.StoreReview{}
	return nil
}

func TestStoreReviewRoutes(t *testing.T) {
	log := logger.New("debug", &bytes.Buffer{})
	tokens := token.NewJWTManager(rbacSecret, rbacIssuer, time.Hour)
	sessions := service.NewSessionService(memory.NewUserRepository(), tokens, map[string]enum.Role{rbacVendorPhone: enum.RoleVendor}, log)
	env := rbacEnv{sessions: sessions}
	customer := env.login(t, rbacCustomerPhone)
	other := env.login(t, "+989121234567")
	vendor := env.login(t, rbacVendorPhone)
	repo := &storeReviewRouteRepo{}
	r, err := router.New(&bootstrap.Config{}, log, middleware.NewErrorHandler(log), middleware.NewAuthMiddleware(sessions), nil, router.Handlers{
		Health:      handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
		Auth:        handler.NewAuthHandler(nil, nil),
		StoreReview: handler.NewStoreReviewHandler(service.NewStoreReviewService(repo)),
	})
	if err != nil {
		t.Fatal(err)
	}

	const list = "/stores/b50e8400-e29b-41d4-a716-446655440000/reviews"
	const own = "/orders/" + reviewOrderID + "/review"
	request := func(method, path, bearer, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(middleware.DevUserHeader, "42")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s returned %d (%s), want %d", method, path, w.Code, w.Body, want)
		}
		return w
	}

	w := request(http.MethodGet, list+"?page=2&limit=1", "", "", http.StatusOK)
	var page dto.StoreReviewListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Items == nil ||
		page.Page != 2 || page.RatingAvg != 4.5 || page.RatingCount != 3 || !page.HasMore || repo.listOffset != 1 {
		t.Fatalf("unexpected review page: %s", w.Body)
	}
	request(http.MethodGet, list+"?page=0", "", "", http.StatusBadRequest)
	request(http.MethodGet, list+"?limit=51", "", "", http.StatusBadRequest)
	request(http.MethodPost, own, "", `{"rating":5}`, http.StatusUnauthorized)
	request(http.MethodPost, own, vendor.AccessToken, `{"rating":5}`, http.StatusForbidden)
	request(http.MethodPost, own, customer.AccessToken, `{"rating":6}`, http.StatusBadRequest)
	request(http.MethodPost, own, customer.AccessToken, `{"rating":2.5}`, http.StatusBadRequest)
	request(http.MethodPost, own, customer.AccessToken, `{"rating":3,"body":"\u0000"}`, http.StatusBadRequest)
	overlong, err := json.Marshal(dto.StoreReviewCreateRequest{Rating: 5, Body: strings.Repeat("آ", 2001)})
	if err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, own, customer.AccessToken, string(overlong), http.StatusBadRequest)
	request(http.MethodPatch, own, customer.AccessToken, `{}`, http.StatusBadRequest)

	w = request(http.MethodPost, own, customer.AccessToken,
		`{"rating":5,"body":"  عالی  ","customer_id":"`+other.User.ID+`"}`, http.StatusCreated)
	if w.Header().Get("Location") != own || repo.customerID != customer.User.ID || repo.orderID != reviewOrderID || repo.review.Body != "عالی" {
		t.Fatalf("request did not use the validated route and session: %s", w.Body)
	}
	request(http.MethodGet, own, other.AccessToken, "", http.StatusNotFound)
	request(http.MethodPatch, own, other.AccessToken, `{"rating":1}`, http.StatusNotFound)
	request(http.MethodDelete, own, other.AccessToken, "", http.StatusNotFound)
	request(http.MethodGet, own, customer.AccessToken, "", http.StatusOK)
	request(http.MethodPatch, own, customer.AccessToken, `{"body":""}`, http.StatusOK)
	if repo.review.Body != "" || repo.review.Rating != 5 {
		t.Fatalf("partial update should clear only the body: %+v", repo.review)
	}
	request(http.MethodDelete, own, customer.AccessToken, "", http.StatusNoContent)
}
