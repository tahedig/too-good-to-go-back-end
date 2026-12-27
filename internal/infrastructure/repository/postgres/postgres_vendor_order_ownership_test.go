package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

func TestPostgresVendorReservationsUseStoreOwner(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewOrderRepository(f.pool)

	var ownerID int64
	var ownerPublicID string
	if err := f.pool.QueryRow(ctx, `
		SELECT u.id, u.public_id::text FROM vendors v JOIN users u ON u.id = v.owner_user_id WHERE v.id = $1`,
		f.vendorID).Scan(&ownerID, &ownerPublicID); err != nil {
		t.Fatal(err)
	}
	if ownerID == f.vendorID {
		t.Fatal("fixture must use distinct vendor and owner IDs")
	}
	otherOwnerID, otherOwnerPublicID := f.user("vendor_owner", "Other owner")
	otherVendorID, _ := f.vendor(otherOwnerID, "Other business")
	otherStoreID, _ := f.store(otherVendorID, "Other store", "other-vendor-reservations", 1)
	pendingStoreID, _ := f.store(f.vendorID, "Pending store", "pending-vendor-reservations", 1)
	if _, err := f.pool.Exec(ctx, "UPDATE stores SET status = 'pending', created_at = now() + interval '1 minute' WHERE id = $1", pendingStoreID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, "UPDATE stores SET accepts_orders = false WHERE id = $1", f.storeID); err != nil {
		t.Fatal(err)
	}

	store, err := repo.GetActiveStoreByVendorUser(ctx, ownerPublicID)
	if err != nil || store.ID != f.storePublicID || !store.IsActive {
		t.Fatalf("expected the approved store even while orders are paused: %+v, %v", store, err)
	}
	if _, err := repo.GetActiveStoreByVendorUser(ctx, f.vendorPublicID); !errors.Is(err, exception.ErrStoreNotFound) {
		t.Fatalf("vendor entity UUID used as login identity: %v", err)
	}

	// A shopper who has not set a profile name must still appear in reservations.
	if _, err := f.pool.Exec(ctx, "UPDATE users SET full_name = NULL WHERE id = $1", f.customerID); err != nil {
		t.Fatal(err)
	}
	orderTime := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	ownedNumericID, owned := f.order(f.customerID, f.storeID, "paid", 15000, orderTime)
	_, foreign := f.order(f.customerID, otherStoreID, "paid", 50000, orderTime)

	filter := repository.VendorOrderFilter{Date: "2026-11-13", Status: "active", Page: 1, Limit: 10}
	list, total, err := repo.ListVendorOrders(ctx, ownerPublicID, filter)
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != owned || list[0].Customer.Name != "" {
		t.Fatalf("unexpected owner reservation list: %+v, total %d, %v", list, total, err)
	}
	summary, err := repo.GetVendorOrderSummary(ctx, ownerPublicID, filter.Date)
	if err != nil || summary.TotalReservedPackages != 1 || summary.ActiveReservationsCount != 1 ||
		summary.DeliveredPackagesCount != 0 || summary.TotalRevenue != 15000 {
		t.Fatalf("unexpected owner reservation summary: %+v, %v", summary, err)
	}
	detail, err := repo.GetVendorOrderByID(ctx, ownerPublicID, owned)
	if err != nil || detail.ID != owned || detail.Customer.Name != "" {
		t.Fatalf("unexpected reservation detail: %+v, %v", detail, err)
	}
	if _, err := repo.GetVendorOrderByID(ctx, ownerPublicID, foreign); !errors.Is(err, exception.ErrOrderNotFound) {
		t.Fatalf("foreign reservation was not hidden: %v", err)
	}
	if _, err := repo.UpdateVendorOrderStatus(ctx, otherOwnerPublicID, owned, enum.OrderStatusReady, ""); !errors.Is(err, exception.ErrOrderNotFound) {
		t.Fatalf("another owner attempted a status update: %v", err)
	}
	if _, err := repo.VerifyPickup(ctx, otherOwnerPublicID, owned, detail.PickupCode); !errors.Is(err, exception.ErrOrderNotFound) {
		t.Fatalf("another owner attempted pickup confirmation: %v", err)
	}

	// A suspended store can still fulfill existing paid reservations.
	if _, err := f.pool.Exec(ctx, "UPDATE stores SET status = 'suspended' WHERE id = $1", f.storeID); err != nil {
		t.Fatal(err)
	}
	ready, err := repo.UpdateVendorOrderStatus(ctx, ownerPublicID, owned, enum.OrderStatusReady, "")
	if err != nil || ready.Status != enum.VendorOrderStatusReadyForPickup {
		t.Fatalf("mark ready: %+v, %v", ready, err)
	}
	delivered, err := repo.VerifyPickup(ctx, ownerPublicID, owned, detail.PickupCode)
	if err != nil || delivered.Status != enum.VendorOrderStatusDelivered {
		t.Fatalf("verify pickup: %+v, %v", delivered, err)
	}

	var confirmedBy int64
	var auditedTransitions int
	err = f.pool.QueryRow(ctx, `
		SELECT confirmed_by, (SELECT count(*) FROM order_status_history
		                       WHERE order_id = orders.id AND actor_user_id = $2
		                         AND to_status IN ('ready', 'completed'))
		FROM orders WHERE id = $1`, ownedNumericID, ownerID).Scan(&confirmedBy, &auditedTransitions)
	if err != nil || confirmedBy != ownerID || auditedTransitions != 2 {
		t.Fatalf("expected the owner user in both audit records: confirmed by %d, audited %d, %v", confirmedBy, auditedTransitions, err)
	}
}
