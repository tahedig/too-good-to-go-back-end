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

const testCommentID = "3f2b8f0e-6c1d-4c53-9a43-0d1d5c7a9e11"

type storeCommentRouteRepo struct {
	repository.StoreCommentRepository
	authorID string
	body     string
}

func (*storeCommentRouteRepo) List(_ context.Context, _ string, _ int, _ int64) ([]model.StoreComment, error) {
	return nil, nil
}

func (r *storeCommentRouteRepo) Create(_ context.Context, _, authorID, body string) (model.StoreComment, error) {
	r.authorID, r.body = authorID, body
	return model.StoreComment{ID: testCommentID, AuthorID: authorID, Body: body}, nil
}

func (r *storeCommentRouteRepo) Update(_ context.Context, _, commentID, authorID, body string) (model.StoreComment, error) {
	if r.authorID != authorID {
		return model.StoreComment{}, repository.ErrStoreCommentNotFound
	}
	r.body = body
	return model.StoreComment{ID: commentID, AuthorID: authorID, Body: body}, nil
}

func (r *storeCommentRouteRepo) Delete(_ context.Context, _, _, authorID string) error {
	if r.authorID != authorID {
		return repository.ErrStoreCommentNotFound
	}
	r.body = ""
	return nil
}

func TestStoreCommentRoutesUseCustomerSession(t *testing.T) {
	log := logger.New("debug", &bytes.Buffer{})
	users := memory.NewUserRepository()
	tokens := token.NewJWTManager(rbacSecret, rbacIssuer, time.Hour)
	sessions := service.NewSessionService(users, tokens, map[string]enum.Role{rbacVendorPhone: enum.RoleVendor}, log)
	env := &rbacEnv{sessions: sessions}
	customer := env.login(t, rbacCustomerPhone)
	other := env.login(t, "+989121234567")
	vendor := env.login(t, rbacVendorPhone)

	repo := &storeCommentRouteRepo{}
	r, err := router.New(&bootstrap.Config{}, log, middleware.NewErrorHandler(log), middleware.NewAuthMiddleware(sessions), nil, router.Handlers{
		Health:       handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
		Auth:         handler.NewAuthHandler(nil, nil),
		StoreComment: handler.NewStoreCommentHandler(service.NewStoreCommentService(repo)),
	})
	if err != nil {
		t.Fatal(err)
	}
	const list = "/stores/550e8400-e29b-41d4-a716-446655440000/comments"
	const individual = list + "/" + testCommentID
	request := func(method, path, accessToken, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(middleware.DevUserHeader, "42")
		if accessToken != "" {
			req.Header.Set("Authorization", "Bearer "+accessToken)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d (%s), want %d", method, path, w.Code, w.Body, want)
		}
		return w
	}

	w := request(http.MethodGet, list, "", "", http.StatusOK)
	var page dto.StoreCommentListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Items == nil || len(page.Items) != 0 || page.Page != 1 || page.HasMore {
		t.Fatalf("unexpected empty page: %s", w.Body)
	}
	request(http.MethodGet, list+"?limit=51", "", "", http.StatusBadRequest)
	request(http.MethodGet, "/stores/invalid/comments", "", "", http.StatusBadRequest)
	request(http.MethodPost, list, "", `{"body":"hello"}`, http.StatusUnauthorized)
	request(http.MethodPost, list, vendor.AccessToken, `{"body":"hello"}`, http.StatusForbidden)
	request(http.MethodPost, list, customer.AccessToken, `{"body":"  \n "}`, http.StatusBadRequest)
	request(http.MethodPost, list, customer.AccessToken, `{"body":"\u0000"}`, http.StatusBadRequest)
	overlong, _ := json.Marshal(dto.StoreCommentRequest{Body: strings.Repeat("آ", 2001)})
	request(http.MethodPost, list, customer.AccessToken, string(overlong), http.StatusBadRequest)

	w = request(http.MethodPost, list, customer.AccessToken, `{"body":"  سلام  ","author_id":"`+other.User.ID+`"}`, http.StatusCreated)
	if w.Header().Get("Location") != individual || repo.authorID != customer.User.ID || repo.body != "سلام" {
		t.Fatalf("unexpected creation: %s, author=%q, body=%q", w.Body, repo.authorID, repo.body)
	}
	request(http.MethodPatch, individual, other.AccessToken, `{"body":"changed"}`, http.StatusNotFound)
	request(http.MethodDelete, individual, other.AccessToken, "", http.StatusNotFound)
	request(http.MethodPatch, individual, customer.AccessToken, `{"body":"edited"}`, http.StatusOK)
	if repo.body != "edited" {
		t.Fatalf("comment body after edit: %q", repo.body)
	}
	request(http.MethodDelete, individual, customer.AccessToken, "", http.StatusNoContent)
}
