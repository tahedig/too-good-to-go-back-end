package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

func TestAdminGlobalLists(t *testing.T) {
	env := newAdminStoreEnv(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	env.globalRepo.AddOffer(model.AdminOffer{
		ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", StoreID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
		Title: "Bag", StoreName: "Store", Status: "active", CreatedAt: now,
	})
	env.globalRepo.AddOrder(model.AdminGlobalOrder{
		ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", StoreID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
		StoreName: "Store", CustomerID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
		CustomerName: "Customer", Status: "paid", CreatedAt: now,
	})
	env.globalRepo.AddCustomer(model.AdminCustomer{
		ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", Name: "Customer",
		Phone: "09120000000", Status: "active", CreatedAt: now,
	})

	for _, path := range []string{"/admin/offers", "/admin/orders", "/admin/customers"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+env.tokens["admin"])
		rec := httptest.NewRecorder()
		env.r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d: %s", path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s: expected no-store cache header, got %q", path, rec.Header().Get("Cache-Control"))
		}
		var response struct {
			Items   []json.RawMessage `json:"items"`
			Summary json.RawMessage   `json:"summary"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("GET %s: invalid JSON: %v", path, err)
		}
		if response.Items == nil || len(response.Items) != 1 {
			t.Errorf("GET %s: expected one non-null item, got %s", path, rec.Body.String())
		}
		if len(response.Summary) == 0 || string(response.Summary) == "null" {
			t.Errorf("GET %s: missing summary: %s", path, rec.Body.String())
		}
	}
}
