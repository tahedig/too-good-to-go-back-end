package postgres

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	adminservice "github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
)

func TestPostgresAdminOrdersStatusAndTehranDayFilters(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminGlobalRepository(f.pool)

	tehran := time.FixedZone("Asia/Tehran", 3*60*60+30*60)
	day := time.Date(2026, 7, 14, 0, 0, 0, 0, tehran)
	end := day.AddDate(0, 0, 1)
	outsideBefore := day.Add(-time.Microsecond)
	outsideAfter := end
	insidePaid := day
	insidePending := day.Add(12 * time.Hour)
	insideReady := end.Add(-time.Microsecond)

	rows := []struct {
		status string
		at     time.Time
	}{
		{"paid", outsideBefore},
		{"paid", insidePaid},
		{"pending_payment", insidePending},
		{"ready", insideReady},
		{"completed", outsideAfter},
	}
	for _, row := range rows {
		f.order(f.customerID, f.storeID, row.status, 1000, row.at)
	}

	q := repository.AdminGlobalListQuery{
		Page: 1, Limit: 100, StoreID: f.storePublicID, VendorID: f.vendorPublicID, Date: "2026-07-14",
	}
	activeQuery := q
	activeQuery.Status = "active"
	active, err := repo.ListOrders(ctx, activeQuery)
	if err != nil {
		t.Fatal(err)
	}
	if active.Total != 3 || len(active.Items) != 3 {
		t.Fatalf("active filter count/list mismatch: total=%d items=%d", active.Total, len(active.Items))
	}
	for _, item := range active.Items {
		if item.Status != "pending_payment" && item.Status != "paid" && item.Status != "ready" {
			t.Errorf("active filter returned status %q", item.Status)
		}
	}

	for _, tc := range []struct {
		status string
		want   int
	}{{"paid", 1}, {"completed", 0}, {"", 3}} {
		filtered := q
		filtered.Status = tc.status
		page, err := repo.ListOrders(ctx, filtered)
		if err != nil {
			t.Fatalf("status %q: %v", tc.status, err)
		}
		completedQuery := q
		completedQuery.Status, completedQuery.Date = "completed", ""
		completedPage, err := repo.ListOrders(ctx, completedQuery)
		if err != nil || completedPage.Total != 1 {
			t.Fatalf("completed status filter outside selected date: total=%d err=%v", completedPage.Total, err)
		}
		if page.Total != tc.want || len(page.Items) != tc.want {
			t.Errorf("status %q: total=%d items=%d, want %d", tc.status, page.Total, len(page.Items), tc.want)
		}
	}

	secondOwnerID, _ := f.user("vendor_owner", "مالک دوم")
	secondVendorID, secondVendorPublicID := f.vendor(secondOwnerID, "فروشگاه دوم")
	secondStoreID, secondStorePublicID := f.store(secondVendorID, "فروشگاه دوم", "admin-test-store-2", 2)
	f.order(f.customerID, secondStoreID, "paid", 1000, insidePaid)

	storeQuery := q
	storeQuery.Status, storeQuery.VendorID = "", ""
	storePage, err := repo.ListOrders(ctx, storeQuery)
	if err != nil || storePage.Total != 3 {
		t.Fatalf("store public-ID filter: total=%d err=%v", storePage.Total, err)
	}
	vendorQuery := q
	vendorQuery.StoreID, vendorQuery.VendorID, vendorQuery.Status = secondStorePublicID, secondVendorPublicID, "paid"
	vendorPage, err := repo.ListOrders(ctx, vendorQuery)
	if err != nil || vendorPage.Total != 1 || len(vendorPage.Items) != 1 {
		t.Fatalf("vendor/store filter: total=%d items=%d err=%v", vendorPage.Total, len(vendorPage.Items), err)
	}
}

func TestPostgresAdminCustomerOrderCountsAndUnknownCustomer(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminGlobalRepository(f.pool)
	now := time.Now().UTC()
	f.order(f.customerID, f.storeID, "paid", 1000, now.Add(-time.Hour))
	f.order(f.customerID, f.storeID, "completed", 2000, now)

	page, err := repo.ListCustomers(ctx, repository.AdminGlobalListQuery{Page: 1, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var customerOrders int
	found := false
	for _, item := range page.Items {
		if item.ID == f.customerPublicID {
			found = true
			customerOrders = item.TotalOrders
		}
	}
	if !found || customerOrders != 2 {
		t.Fatalf("customer total order count: found=%v count=%d, want 2", found, customerOrders)
	}

	svc := adminservice.NewAdminGlobalService(repo)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.NewErrorHandler(slog.Default()).Handle())
	globalHandler := handler.NewAdminGlobalHandler(svc)
	r.GET("/admin/customers/:id", globalHandler.GetCustomer)
	req := httptest.NewRequest(http.MethodGet, "/admin/customers/11111111-1111-4111-8111-111111111111", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown customer should return HTTP 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPostgresAdminOrderDetailItemsAndPublicIDs(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	secondOfferID, secondOfferPublicID := f.offer(f.storeID, "Second product", "admin-test-offer-2", 1)
	orderDBID, orderPublicID := f.order(f.customerID, f.storeID, "paid", 30000, time.Now().UTC())
	f.orderItem(orderDBID, f.storeID, f.offerID, "First snapshot", 1, 10000)
	f.orderItem(orderDBID, f.storeID, secondOfferID, "Second snapshot", 1, 20000)

	repo := NewAdminGlobalRepository(f.pool)
	detail, err := repo.GetOrder(ctx, orderPublicID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.ID != orderPublicID || detail.StoreID != f.storePublicID ||
		detail.VendorID != f.vendorPublicID || detail.VendorName != "فروشگاه آزمایشی" ||
		detail.VendorOwnerName != "مالک فروشگاه" {
		t.Fatalf("incorrect public IDs/vendor fields: %+v", detail)
	}
	if len(detail.Items) != 2 || detail.Items[0].OfferID != f.offerPublicID ||
		detail.Items[1].OfferID != secondOfferPublicID ||
		detail.Items[0].Title != "First snapshot" || detail.Items[1].Title != "Second snapshot" {
		t.Fatalf("order detail items: %+v", detail.Items)
	}

	svc := adminservice.NewAdminGlobalService(repo)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.NewErrorHandler(slog.Default()).Handle())
	globalHandler := handler.NewAdminGlobalHandler(svc)
	r.GET("/admin/orders/:id", globalHandler.GetOrder)
	req := httptest.NewRequest(http.MethodGet, "/admin/orders/"+orderPublicID, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET order detail: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.Bytes()
	var response map[string]any
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	expectedIDs := map[string]string{
		"id": orderPublicID, "store_id": f.storePublicID, "vendor_id": f.vendorPublicID,
		"customer_id": f.customerPublicID, "offer_id": f.offerPublicID,
	}
	for field, expected := range expectedIDs {
		if response[field] != expected {
			t.Fatalf("serialized %s=%v, want public ID %s: %s", field, response[field], expected, raw)
		}
	}
	for _, internalID := range []int64{orderDBID, f.storeID, f.vendorID, f.customerID, f.offerID, secondOfferID} {
		if response["id"] == strconv.FormatInt(internalID, 10) ||
			response["store_id"] == strconv.FormatInt(internalID, 10) ||
			response["vendor_id"] == strconv.FormatInt(internalID, 10) ||
			response["customer_id"] == strconv.FormatInt(internalID, 10) ||
			response["offer_id"] == strconv.FormatInt(internalID, 10) {
			t.Fatalf("serialized response contains internal ID %d: %s", internalID, raw)
		}
	}
	if response["id"] != orderPublicID || response["vendor_id"] != f.vendorPublicID {
		t.Fatalf("serialized response contains wrong public identifiers: %s", raw)
	}
	for _, field := range []string{"id", "store_id", "vendor_id", "customer_id", "offer_id"} {
		if _, ok := response[field].(string); !ok {
			t.Fatalf("identifier field %s is not a public UUID string: %s", field, raw)
		}
	}
	items, ok := response["items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("serialized items field is missing: %s", raw)
	}
	for i, rawItem := range items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			t.Fatalf("serialized item has unexpected shape: %s", raw)
		}
		wantOfferID := []string{f.offerPublicID, secondOfferPublicID}[i]
		if got, ok := item["offer_id"].(string); !ok || got != wantOfferID {
			t.Fatalf("item offer ID=%v, want public ID %s: %s", item["offer_id"], wantOfferID, raw)
		}
	}
	if !json.Valid(raw) {
		t.Fatalf("serialized response is invalid JSON: %s", raw)
	}
}
