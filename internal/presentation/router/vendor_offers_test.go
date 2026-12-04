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

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/memory"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/token"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/router"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

type vendorOfferEnv struct {
	r        *gin.Engine
	repo     *memory.VendorOfferRepository
	vendorID string
	vendorTx string
	custTx   string
}

func newVendorOfferEnv(t *testing.T) *vendorOfferEnv {
	t.Helper()
	log := logger.New("error", &bytes.Buffer{})
	sessions := service.NewSessionService(
		memory.NewUserRepository(),
		token.NewJWTManager(rbacSecret, rbacIssuer, time.Hour),
		map[string]enum.Role{rbacVendorPhone: enum.RoleVendor},
		log,
	)
	repo := memory.NewVendorOfferRepository()
	r, err := router.New(
		&bootstrap.Config{},
		log,
		middleware.NewErrorHandler(log),
		middleware.NewAuthMiddleware(sessions),
		nil,
		router.Handlers{
			Health:      handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
			Auth:        handler.NewAuthHandler(nil, nil),
			VendorOffer: handler.NewVendorOfferHandler(service.NewVendorOfferService(repo)),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	vAuth, err := sessions.Login(context.Background(), rbacVendorPhone)
	if err != nil {
		t.Fatal(err)
	}
	cAuth, err := sessions.Login(context.Background(), rbacCustomerPhone)
	if err != nil {
		t.Fatal(err)
	}
	repo.SeedStore(vAuth.User.ID, vendorStoreOne, true)
	repo.SeedStore(vAuth.User.ID, vendorStoreTwo, false)
	return &vendorOfferEnv{
		r:        r,
		repo:     repo,
		vendorID: vAuth.User.ID,
		vendorTx: "Bearer " + vAuth.AccessToken,
		custTx:   "Bearer " + cAuth.AccessToken,
	}
}

func (e *vendorOfferEnv) do(method, path, auth, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	return w
}

func TestVendorOfferManagementLifecycle(t *testing.T) {
	e := newVendorOfferEnv(t)

	if w := e.do(http.MethodGet, "/vendor/stores/"+vendorStoreOne+"/offers", e.custTx, ""); w.Code != http.StatusForbidden {
		t.Fatalf("customer GET vendor offers: got %d, want 403", w.Code)
	}

	createBody := `{
		"title": "بسته غافلگیری نانوایی",
		"description": "شامل نان تازه و شیرینی روز با تخفیف ویژه",
		"offer_type": "surprise_bag",
		"original_price": 100000,
		"discount_price": 45000,
		"quantity": 5,
		"pickup_date": "2026-12-05",
		"pickup_start_time": "18:00",
		"pickup_end_time": "20:00",
		"allergens": ["gluten", "sesame"],
		"images": ["https://example.com/bread.jpg"],
		"status": "draft"
	}`
	w := e.do(http.MethodPost, "/vendor/stores/"+vendorStoreOne+"/offers", e.vendorTx, createBody)
	if w.Code != http.StatusCreated {
		t.Fatalf("create offer: %d %s", w.Code, w.Body.String())
	}
	var created dto.VendorOfferResponse
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != "draft" || created.DiscountPercent != 55 || len(created.Images) != 1 {
		t.Fatalf("unexpected created offer: %+v", created)
	}

	w = e.do(http.MethodGet, "/api/v1/vendor/stores/"+vendorStoreOne+"/offers?status=draft", e.vendorTx, "")
	if w.Code != http.StatusOK {
		t.Fatalf("list offers: %d %s", w.Code, w.Body.String())
	}
	var list dto.VendorOfferListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Offers) != 1 {
		t.Fatalf("unexpected list: %+v err=%v", list, err)
	}

	w = e.do(http.MethodPatch, "/vendor/offers/"+created.ID, e.vendorTx, `{"title":"بسته ویژه عصرانه","quantity":8}`)
	if w.Code != http.StatusOK {
		t.Fatalf("patch offer: %d %s", w.Code, w.Body.String())
	}

	w = e.do(http.MethodPost, "/vendor/offers/"+created.ID+"/publish", e.vendorTx, "")
	if w.Code != http.StatusOK {
		t.Fatalf("publish offer: %d %s", w.Code, w.Body.String())
	}
	var pub dto.VendorOfferResponse
	_ = json.Unmarshal(w.Body.Bytes(), &pub)
	if pub.Status != "active" || pub.PublishedAt == nil {
		t.Fatalf("expected active published offer, got %+v", pub)
	}

	w = e.do(http.MethodPost, "/vendor/offers/"+created.ID+"/unpublish", e.vendorTx, "")
	if w.Code != http.StatusOK {
		t.Fatalf("unpublish offer: %d %s", w.Code, w.Body.String())
	}

	w = e.do(http.MethodPost, "/vendor/stores/"+vendorStoreTwo+"/offers", e.vendorTx, `{
		"title":"بسته تست","description":"توضیحات کامل حداقل ده کاراکتر","original_price":50000,"discount_price":20000,
		"quantity":2,"pickup_date":"2026-12-05","pickup_start_time":"18:00","pickup_end_time":"19:00","status":"published"
	}`)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 publishing on unapproved store, got %d %s", w.Code, w.Body.String())
	}

	e.repo.MarkHasOrders(created.ID)
	if w := e.do(http.MethodDelete, "/vendor/offers/"+created.ID, e.vendorTx, ""); w.Code != http.StatusConflict {
		t.Fatalf("expected 409 when offer has orders, got %d %s", w.Code, w.Body.String())
	}
}
