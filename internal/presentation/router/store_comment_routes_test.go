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
	vendorID string
	likes    map[string]bool
	reports  map[string]string
	reply    *model.StoreCommentReply
}

func (r *storeCommentRouteRepo) List(ctx context.Context, storeID, viewerID string, _ int, offset int64) (model.StoreCommentPage, error) {
	if r.body == "" {
		return model.StoreCommentPage{}, nil
	}
	page := model.StoreCommentPage{TotalCount: 1}
	if offset == 0 {
		comment, err := r.Get(ctx, storeID, testCommentID, viewerID)
		if err != nil {
			return page, err
		}
		page.Items = []model.StoreComment{comment}
	}
	return page, nil
}

func (r *storeCommentRouteRepo) Get(_ context.Context, _, commentID, viewerID string) (model.StoreComment, error) {
	name := "Test author"
	return model.StoreComment{
		ID: commentID, AuthorID: r.authorID, Body: r.body, AuthorDisplayName: &name,
		LikeCount: int64(len(r.likes)), LikedByViewer: r.likes[viewerID], Reply: r.reply,
	}, nil
}

func (r *storeCommentRouteRepo) SetLike(_ context.Context, _, _, viewerID string, liked bool) (model.StoreCommentLike, error) {
	if liked {
		r.likes[viewerID] = true
	} else {
		delete(r.likes, viewerID)
	}
	return model.StoreCommentLike{LikeCount: int64(len(r.likes)), LikedByViewer: liked}, nil
}

func (r *storeCommentRouteRepo) Report(_ context.Context, _, _, reporterID, reason string) (model.StoreCommentReport, error) {
	if _, exists := r.reports[reporterID]; exists {
		return model.StoreCommentReport{}, repository.ErrStoreCommentReportExists
	}
	r.reports[reporterID] = reason
	return model.StoreCommentReport{ID: testCommentID}, nil
}

func (r *storeCommentRouteRepo) Reply(_ context.Context, _, _, vendorID, body string) (model.StoreCommentReply, error) {
	if vendorID != r.vendorID {
		return model.StoreCommentReply{}, repository.ErrStoreCommentReplyForbidden
	}
	r.reply = &model.StoreCommentReply{Body: body}
	return *r.reply, nil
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
	const otherVendorPhone = "+989121234568"
	sessions := service.NewSessionService(users, tokens, map[string]enum.Role{
		rbacVendorPhone: enum.RoleVendor, otherVendorPhone: enum.RoleVendor, rbacAdminPhone: enum.RoleAdmin,
	}, log)
	env := &rbacEnv{sessions: sessions}
	customer := env.login(t, rbacCustomerPhone)
	other := env.login(t, "+989121234567")
	vendor := env.login(t, rbacVendorPhone)

	otherVendor := env.login(t, otherVendorPhone)
	admin := env.login(t, rbacAdminPhone)
	repo := &storeCommentRouteRepo{vendorID: vendor.User.ID, likes: make(map[string]bool), reports: make(map[string]string)}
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

	const retrySafeLikeCount = 1
	likePath := individual + "/like"
	reportPath := individual + "/reports"
	replyPath := individual + "/reply"
	request(http.MethodPut, likePath, "", "", http.StatusUnauthorized)
	request(http.MethodPut, likePath, admin.AccessToken, "", http.StatusForbidden)
	request(http.MethodPut, likePath, vendor.AccessToken, "", http.StatusOK)
	w = request(http.MethodPut, likePath, vendor.AccessToken, "", http.StatusOK)
	var like dto.StoreCommentLikeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &like); err != nil || like.LikeCount != retrySafeLikeCount || !like.LikedByViewer {
		t.Fatalf("unexpected like response: %s", w.Body)
	}
	w = request(http.MethodGet, individual, "expired-token", "", http.StatusOK)
	var comment dto.StoreCommentResponse
	if err := json.Unmarshal(w.Body.Bytes(), &comment); err != nil || comment.LikedByViewer ||
		comment.LikeCount != 1 || comment.AuthorDisplayName == nil || comment.Reply != nil {
		t.Fatalf("unexpected guest comment: %s", w.Body)
	}
	w = request(http.MethodGet, list+"?limit=1", vendor.AccessToken, "", http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.TotalCount != 1 || len(page.Items) != 1 || !page.Items[0].LikedByViewer {
		t.Fatalf("unexpected authenticated page: %s", w.Body)
	}
	w = request(http.MethodGet, list+"?page=2&limit=1", "", "", http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.TotalCount != 1 || len(page.Items) != 0 || page.HasMore {
		t.Fatalf("unexpected page past the end: %s", w.Body)
	}
	request(http.MethodDelete, likePath, vendor.AccessToken, "", http.StatusOK)
	w = request(http.MethodDelete, likePath, vendor.AccessToken, "", http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &like); err != nil || like.LikeCount != 0 || like.LikedByViewer {
		t.Fatalf("unexpected unlike response: %s", w.Body)
	}

	request(http.MethodPost, reportPath, vendor.AccessToken, `{"reason":"  "}`, http.StatusBadRequest)
	request(http.MethodPost, reportPath, customer.AccessToken, `{"reason":"  Spam  "}`, http.StatusCreated)
	if repo.reports[customer.User.ID] != "Spam" {
		t.Fatalf("report reason was not trimmed: %q", repo.reports[customer.User.ID])
	}
	w = request(http.MethodPost, reportPath, customer.AccessToken, `{"reason":"Spam"}`, http.StatusConflict)
	if got := decodeError(t, w); got.Code != "CONFLICT" {
		t.Fatalf("unexpected duplicate error: %+v", got)
	}
	request(http.MethodPost, reportPath, vendor.AccessToken, `{"reason":"Spam"}`, http.StatusCreated)
	request(http.MethodPut, replyPath, customer.AccessToken, `{"body":"Hello"}`, http.StatusForbidden)
	request(http.MethodPut, replyPath, otherVendor.AccessToken, `{"body":"Hello"}`, http.StatusForbidden)
	request(http.MethodPut, replyPath, vendor.AccessToken, `{"body":"Hello"}`, http.StatusOK)
	request(http.MethodPut, replyPath, vendor.AccessToken, `{"body":"Updated reply"}`, http.StatusOK)
	w = request(http.MethodGet, individual, "", "", http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &comment); err != nil || comment.Reply == nil || comment.Reply.Body != "Updated reply" {
		t.Fatalf("guest read did not return the saved reply: %s", w.Body)
	}

	request(http.MethodPatch, individual, other.AccessToken, `{"body":"changed"}`, http.StatusNotFound)
	request(http.MethodDelete, individual, other.AccessToken, "", http.StatusNotFound)
	request(http.MethodPatch, individual, customer.AccessToken, `{"body":"edited"}`, http.StatusOK)
	if repo.body != "edited" {
		t.Fatalf("comment body after edit: %q", repo.body)
	}
	request(http.MethodDelete, individual, customer.AccessToken, "", http.StatusNoContent)
}
