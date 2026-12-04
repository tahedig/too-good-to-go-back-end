package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type adminPGFixture struct {
	t                *testing.T
	pool             *pgxpool.Pool
	adminID          int64
	adminPublicID    string
	customerID       int64
	customerPublicID string
	vendorID         int64
	vendorPublicID   string
	storeID          int64
	storePublicID    string
	offerID          int64
	offerPublicID    string
	nextPhone        int
	nextOrderCode    int
	nextEntitySuffix int
}

func newAdminPGFixture(t *testing.T) *adminPGFixture {
	t.Helper()
	f := &adminPGFixture{t: t, pool: newTestPool(t, true), nextPhone: 1, nextOrderCode: 1, nextEntitySuffix: 1}
	f.adminID, f.adminPublicID = f.user("admin", "مدیر")
	f.customerID, f.customerPublicID = f.user("customer", "مشتری")
	ownerID, _ := f.user("vendor_owner", "مالک فروشگاه")
	f.vendorID, f.vendorPublicID = f.vendor(ownerID, "فروشگاه آزمایشی")
	f.storeID, f.storePublicID = f.store(f.vendorID, "فروشگاه آزمایشی", "admin-test-store", 1)
	f.offerID, f.offerPublicID = f.offer(f.storeID, "محصول آزمایشی", "admin-test-offer", 1)
	return f
}

func (f *adminPGFixture) user(role, name string) (int64, string) {
	f.t.Helper()
	phone := fmt.Sprintf("+9890%08d", f.nextPhone)
	f.nextPhone++
	var id int64
	var publicID string
	if err := f.pool.QueryRow(context.Background(),
		`INSERT INTO users (phone,full_name) VALUES ($1,$2) RETURNING id,public_id::text`,
		phone, name).Scan(&id, &publicID); err != nil {
		f.t.Fatalf("insert %s user: %v", role, err)
	}
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE code=$2`, id, role); err != nil {
		f.t.Fatalf("assign %s role: %v", role, err)
	}
	return id, publicID
}

func (f *adminPGFixture) vendor(ownerID int64, name string) (int64, string) {
	f.t.Helper()
	var id int64
	var publicID string
	if err := f.pool.QueryRow(context.Background(),
		`INSERT INTO vendors(owner_user_id,business_name) VALUES($1,$2) RETURNING id,public_id::text`,
		ownerID, name).Scan(&id, &publicID); err != nil {
		f.t.Fatalf("insert vendor: %v", err)
	}
	return id, publicID
}

func (f *adminPGFixture) store(vendorID int64, name, slug string, categoryID int16) (int64, string) {
	f.t.Helper()
	var id int64
	var publicID string
	err := f.pool.QueryRow(context.Background(), `
INSERT INTO stores(vendor_id,category_id,name,slug,biography,city,address_line,location,status,approved_by,approved_at)
VALUES($1,$2,$3,$4,'Test store','Tehran','Test address',
       ST_SetSRID(ST_MakePoint(51.41,35.70),4326)::geography,'approved',$5,now())
RETURNING id,public_id::text`, vendorID, categoryID, name, slug, f.adminID).Scan(&id, &publicID)
	if err != nil {
		f.t.Fatalf("insert store: %v", err)
	}
	return id, publicID
}

func (f *adminPGFixture) offer(storeID int64, title, slug string, categoryID int16) (int64, string) {
	f.t.Helper()
	now := time.Now().UTC()
	var id int64
	var publicID string
	err := f.pool.QueryRow(context.Background(), `
INSERT INTO offers(store_id,category_id,offer_type,title,description,original_price,discount_price,
                   quantity_total,quantity_available,pickup_start,pickup_end,status,allergens_declared)
VALUES($1,$2,'surprise_bag',$3,'Test offer',20000,10000,100,100,$4,$5,'active',true)
RETURNING id,public_id::text`, storeID, categoryID, title, now.Add(time.Hour), now.Add(48*time.Hour)).Scan(&id, &publicID)
	if err != nil {
		f.t.Fatalf("insert offer %s: %v", slug, err)
	}
	return id, publicID
}

func (f *adminPGFixture) order(userID, storeID int64, status string, total int64, createdAt time.Time) (int64, string) {
	f.t.Helper()
	code := fmt.Sprintf("%04d", f.nextOrderCode)
	qr := fmt.Sprintf("admin-test-qr-%d", f.nextOrderCode)
	f.nextOrderCode++
	var id int64
	var publicID string
	err := f.pool.QueryRow(context.Background(), `
INSERT INTO orders(user_id,store_id,status,items_total,service_fee,total_amount,commission_rate,
                   commission_amount,vendor_payout,pickup_code,qr_token,reserved_until,created_at)
VALUES($1,$2,$3::order_status,$4,0,$4,0,0,$4,$5,$6,$7,$8)
RETURNING id,public_id::text`, userID, storeID, status, total, code, qr,
		createdAt.Add(time.Hour), createdAt).Scan(&id, &publicID)
	if err != nil {
		f.t.Fatalf("insert order: %v", err)
	}
	return id, publicID
}

func (f *adminPGFixture) orderItem(orderID, storeID, offerID int64, title string, quantity int, unitPrice int64) {
	f.t.Helper()
	_, err := f.pool.Exec(context.Background(), `
INSERT INTO order_items(order_id,store_id,offer_id,title_snapshot,quantity,unit_original_price,unit_price)
VALUES($1,$2,$3,$4,$5,$6,$7)`, orderID, storeID, offerID, title, quantity, unitPrice+5000, unitPrice)
	if err != nil {
		f.t.Fatalf("insert order item: %v", err)
	}
}

func (f *adminPGFixture) uniqueSuffix() int {
	f.t.Helper()
	suffix := f.nextEntitySuffix
	f.nextEntitySuffix++
	return suffix
}

func (f *adminPGFixture) audit(action, entityType, entityID string) model.AdminAudit {
	return model.AdminAudit{
		AdminPublicID: f.adminPublicID,
		Action:        action,
		EntityType:    entityType,
		EntityID:      entityID,
		Details:       map[string]any{"source": "integration-test"},
		IP:            "127.0.0.1",
		UserAgent:     "admin-integration-test",
		RequestID:     fmt.Sprintf("admin-test-%d", f.uniqueSuffix()),
	}
}
