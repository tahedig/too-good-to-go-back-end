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
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/memory"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/token"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/router"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

type vendorFinanceEnv struct {
	r        *gin.Engine
	repo     *memory.VendorFinanceRepository
	vendorID string
	vendorTx string
	custTx   string
}

func newVendorFinanceEnv(t *testing.T) *vendorFinanceEnv {
	t.Helper()
	log := logger.New("error", &bytes.Buffer{})
	sessions := service.NewSessionService(
		memory.NewUserRepository(),
		token.NewJWTManager(rbacSecret, rbacIssuer, time.Hour),
		map[string]enum.Role{rbacVendorPhone: enum.RoleVendor},
		log,
	)
	repo := memory.NewVendorFinanceRepository()
	r, err := router.New(
		&bootstrap.Config{},
		log,
		middleware.NewErrorHandler(log),
		middleware.NewAuthMiddleware(sessions),
		nil,
		router.Handlers{
			Health:        handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
			Auth:          handler.NewAuthHandler(nil, nil),
			VendorFinance: handler.NewVendorFinanceHandler(service.NewVendorFinanceService(repo)),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	vAuth, _ := sessions.Login(context.Background(), rbacVendorPhone)
	cAuth, _ := sessions.Login(context.Background(), rbacCustomerPhone)
	repo.SeedTransaction(vAuth.User.ID, model.VendorTransaction{
		OrderID:          "ord-1",
		OrderNumber:      "TG-1001",
		StoreID:          vendorStoreOne,
		StoreName:        "نانوایی ولیعصر",
		GrossAmount:      1000000,
		CommissionRate:   10,
		CommissionAmount: 100000,
		NetAmount:        900000,
		Status:           "completed",
		CreatedAt:        time.Now().UTC(),
	})
	return &vendorFinanceEnv{
		r:        r,
		repo:     repo,
		vendorID: vAuth.User.ID,
		vendorTx: "Bearer " + vAuth.AccessToken,
		custTx:   "Bearer " + cAuth.AccessToken,
	}
}

func (e *vendorFinanceEnv) do(method, path, auth, body string) *httptest.ResponseRecorder {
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

func TestVendorFinanceEndpoints(t *testing.T) {
	e := newVendorFinanceEnv(t)

	if w := e.do(http.MethodGet, "/vendor/finance/overview", e.custTx, ""); w.Code != http.StatusForbidden {
		t.Fatalf("customer GET finance overview: got %d, want 403", w.Code)
	}

	// Overview
	w := e.do(http.MethodGet, "/vendor/finance/overview?store_id="+vendorStoreOne, e.vendorTx, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET finance overview: %d %s", w.Code, w.Body.String())
	}
	var ov dto.VendorFinanceOverviewResponse
	_ = json.Unmarshal(w.Body.Bytes(), &ov)
	if ov.GrossRevenue != 1000000 || ov.Commission != 100000 || ov.NetRevenue != 900000 || ov.AvailableBalance != 900000 {
		t.Fatalf("unexpected overview: %+v", ov)
	}

	// Transactions
	w = e.do(http.MethodGet, "/vendor/finance/transactions?store_id="+vendorStoreOne, e.vendorTx, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET transactions: %d %s", w.Code, w.Body.String())
	}
	var txs dto.VendorFinanceTransactionsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &txs)
	if len(txs.Transactions) != 1 || txs.Pagination.TotalItems != 1 {
		t.Fatalf("unexpected transactions: %+v", txs)
	}

	// Plans & Plan upgrade request
	w = e.do(http.MethodGet, "/vendor/finance/plans", e.vendorTx, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET plans: %d %s", w.Code, w.Body.String())
	}
	w = e.do(http.MethodPost, "/vendor/finance/plan-upgrade-requests", e.vendorTx, `{"plan_code":"pro"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST plan upgrade: %d %s", w.Code, w.Body.String())
	}

	// Payout request (valid + insufficient balance)
	w = e.do(http.MethodPost, "/vendor/finance/payout-requests", e.vendorTx, `{
		"store_id": "`+vendorStoreOne+`",
		"amount": 500000,
		"account_holder": "فروشنده نمونه",
		"iban": "IR123456789012345678901234"
	}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST payout request: %d %s", w.Code, w.Body.String())
	}

	// Exceeds remaining 400,000 balance
	w = e.do(http.MethodPost, "/vendor/finance/payout-requests", e.vendorTx, `{
		"store_id": "`+vendorStoreOne+`",
		"amount": 500000,
		"account_holder": "فروشنده نمونه",
		"iban": "IR123456789012345678901234"
	}`)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for insufficient balance, got %d %s", w.Code, w.Body.String())
	}

	// Settlements list
	w = e.do(http.MethodGet, "/api/v1/vendor/finance/settlements?store_id="+vendorStoreOne, e.vendorTx, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET settlements: %d %s", w.Code, w.Body.String())
	}
	var setts dto.VendorFinanceSettlementsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &setts)
	if len(setts.Settlements) != 1 {
		t.Fatalf("expected 1 settlement, got %+v", setts)
	}
}
