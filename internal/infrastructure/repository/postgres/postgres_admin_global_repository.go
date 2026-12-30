package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type adminGlobalRepository struct {
	pool *pgxpool.Pool
}

func NewAdminGlobalRepository(pool *pgxpool.Pool) repository.AdminGlobalRepository {
	return &adminGlobalRepository{pool: pool}
}

var _ repository.AdminGlobalRepository = (*adminGlobalRepository)(nil)

func (r *adminGlobalRepository) ListOffers(ctx context.Context, q repository.AdminGlobalListQuery) (*repository.AdminOfferPage, error) {
	page := &repository.AdminOfferPage{
		Items: []model.AdminOffer{},
		Page:  q.Page,
		Limit: q.Limit,
	}
	err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)::int,
       COUNT(*) FILTER (WHERE o.status = 'draft')::int,
       COUNT(*) FILTER (WHERE o.status = 'active')::int,
       COUNT(*) FILTER (WHERE o.status = 'inactive')::int,
       COUNT(*) FILTER (WHERE o.status = 'sold_out')::int,
       COUNT(*) FILTER (WHERE o.status = 'expired')::int,
              COUNT(*) FILTER (WHERE o.status = 'cancelled')::int,
              COUNT(*) FILTER (WHERE o.status='active')::int,
              COALESCE(SUM(o.quantity_available) FILTER (WHERE o.status='active'),0)::int,
              (SELECT COALESCE(SUM(oi.quantity),0)::int
               FROM order_items oi JOIN orders oo ON oo.id=oi.order_id
               WHERE oo.status IN ('pending_payment','paid','ready'))::int
FROM offers o
JOIN stores s ON s.id = o.store_id
WHERE o.deleted_at IS NULL AND s.deleted_at IS NULL`).Scan(
		&page.Summary.Total, &page.Summary.Draft, &page.Summary.Active,
		&page.Summary.Inactive, &page.Summary.SoldOut, &page.Summary.Expired,
		&page.Summary.Cancelled, &page.Summary.ActiveOffers,
		&page.Summary.AvailablePacks, &page.Summary.ReservedPacks,
	)
	if err != nil {
		return nil, err
	}

	where := `
FROM offers o
JOIN stores s ON s.id = o.store_id
JOIN vendors v ON v.id = s.vendor_id
JOIN users u ON u.id = v.owner_user_id
LEFT JOIN categories oc ON oc.id = o.category_id
LEFT JOIN categories sc ON sc.id = s.category_id
WHERE o.deleted_at IS NULL AND s.deleted_at IS NULL
  AND ($1 = '' OR ($1='inactive' AND o.status <> 'active') OR o.status::text = $1)
  AND ($2 = '' OR o.title ILIKE '%' || $2 || '%' ESCAPE E'\\' OR s.name ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR COALESCE(u.full_name, '') ILIKE '%' || $2 || '%' ESCAPE E'\\')
  AND ($3 = 0 OR COALESCE(o.category_id, s.category_id) = $3)`
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) `+where, q.Status, q.Search, q.CategoryID).Scan(&page.Total); err != nil {
		return nil, err
	}
	offset := (q.Page - 1) * q.Limit
	rows, err := r.pool.Query(ctx, `
SELECT o.public_id::text, s.public_id::text, s.name, COALESCE(u.full_name, ''),
       COALESCE(oc.name_fa, sc.name_fa, ''), o.title, o.description, o.offer_type::text,
       o.image_url, o.original_price, o.discount_price, o.quantity_total, o.quantity_available,
       (SELECT COALESCE(SUM(oi.quantity), 0)::int
        FROM order_items oi JOIN orders oo ON oo.id = oi.order_id
        WHERE oi.offer_id = o.id AND oo.status IN ('pending_payment', 'paid', 'ready')),
       o.status::text, (o.status = 'active'), COALESCE(s.address_line, ''),
       o.pickup_start, o.pickup_end, o.cancellation_deadline, o.created_at
`+where+`
ORDER BY o.created_at DESC, o.id DESC
LIMIT $4 OFFSET $5`, q.Status, q.Search, q.CategoryID, q.Limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item model.AdminOffer
		if err := rows.Scan(
			&item.ID, &item.StoreID, &item.StoreName, &item.OwnerName, &item.Category,
			&item.Title, &item.Description, &item.OfferType, &item.ImageURL,
			&item.OriginalPrice, &item.DiscountPrice, &item.QuantityTotal, &item.QuantityAvailable,
			&item.ReservedCount,
			&item.Status, &item.IsActive, &item.Address, &item.PickupStart, &item.PickupEnd,
			&item.CancelDeadline, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return page, nil
}

func (r *adminGlobalRepository) ListOrders(ctx context.Context, q repository.AdminGlobalListQuery) (*repository.AdminOrderPage, error) {
	page := &repository.AdminOrderPage{
		Items: []model.AdminGlobalOrder{},
		Page:  q.Page,
		Limit: q.Limit,
	}
	err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)::int,
       COUNT(*) FILTER (WHERE status IN ('pending_payment', 'paid', 'ready'))::int,
       COUNT(*) FILTER (WHERE status = 'pending_payment')::int,
       COUNT(*) FILTER (WHERE status = 'paid')::int,
       COUNT(*) FILTER (WHERE status = 'ready')::int,
       COUNT(*) FILTER (WHERE status = 'completed')::int,
       COUNT(*) FILTER (WHERE status = 'cancelled')::int,
       COUNT(*) FILTER (WHERE status = 'expired')::int,
       COUNT(*) FILTER (WHERE status = 'no_show')::int,
       COUNT(*) FILTER (WHERE status IN ('pending_payment','paid','ready'))::int,
       (SELECT COALESCE(SUM(oi.quantity),0)::int FROM order_items oi JOIN orders oo ON oo.id=oi.order_id
        WHERE oo.status IN ('pending_payment','paid','ready')),
       COALESCE(SUM(total_amount) FILTER (WHERE status NOT IN ('cancelled','expired')),0)::bigint,
       COUNT(*) FILTER (WHERE status='completed' AND (completed_at AT TIME ZONE 'Asia/Tehran')::date=(now() AT TIME ZONE 'Asia/Tehran')::date)::int
FROM orders`).Scan(
		&page.Summary.Total, &page.Summary.Active, &page.Summary.PendingPayment,
		&page.Summary.Paid, &page.Summary.Ready, &page.Summary.Completed,
		&page.Summary.Cancelled, &page.Summary.Expired, &page.Summary.NoShow,
		&page.Summary.ActiveReservations, &page.Summary.ReservedPacks,
		&page.Summary.TotalValue, &page.Summary.DeliveredToday,
	)
	if err != nil {
		return nil, err
	}

	where := `
FROM orders o
JOIN stores s ON s.id = o.store_id
JOIN users u ON u.id = o.user_id
WHERE ($1 = '' OR
       ($1 = 'active' AND o.status IN ('pending_payment','paid','ready')) OR
       ($1 <> 'active' AND o.status::text = $1))
  AND ($2 = '' OR s.name ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR COALESCE(u.full_name, '') ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR COALESCE(u.phone, '') ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR o.public_id::text ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id=o.id AND oi.title_snapshot ILIKE '%'||$2||'%' ESCAPE E'\\'))
  AND ($3='' OR s.public_id::text=$3)
  AND ($4='' OR EXISTS (SELECT 1 FROM vendors v WHERE v.id=s.vendor_id AND v.public_id=$4::uuid))
  AND ($5='' OR (o.created_at >= ($5::date)::timestamp AT TIME ZONE 'Asia/Tehran'
                 AND o.created_at < (($5::date + 1))::timestamp AT TIME ZONE 'Asia/Tehran'))`
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) `+where, q.Status, q.Search, q.StoreID, q.VendorID, q.Date).Scan(&page.Total); err != nil {
		return nil, err
	}
	offset := (q.Page - 1) * q.Limit
	rows, err := r.pool.Query(ctx, `
SELECT o.public_id::text, s.public_id::text, s.name,
       u.public_id::text, COALESCE(NULLIF(u.full_name, ''), u.phone, ''),
       COALESCE(SUM(oi.quantity), 0)::int, o.total_amount, o.status::text, o.created_at
FROM orders o
JOIN stores s ON s.id = o.store_id
JOIN users u ON u.id = o.user_id
LEFT JOIN order_items oi ON oi.order_id = o.id
WHERE ($1 = '' OR
       ($1 = 'active' AND o.status IN ('pending_payment','paid','ready')) OR
       ($1 <> 'active' AND o.status::text = $1))
  AND ($2 = '' OR s.name ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR COALESCE(u.full_name, '') ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR COALESCE(u.phone, '') ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR o.public_id::text ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id=o.id AND oi.title_snapshot ILIKE '%'||$2||'%' ESCAPE E'\\'))
  AND ($3='' OR s.public_id::text=$3)
  AND ($4='' OR EXISTS (SELECT 1 FROM vendors v WHERE v.id=s.vendor_id AND v.public_id=$4::uuid))
  AND ($5='' OR (o.created_at >= ($5::date)::timestamp AT TIME ZONE 'Asia/Tehran'
                 AND o.created_at < (($5::date + 1))::timestamp AT TIME ZONE 'Asia/Tehran'))
GROUP BY o.id, o.public_id, s.public_id, s.name, u.public_id, u.full_name, u.phone,
         o.total_amount, o.status, o.created_at
ORDER BY o.created_at DESC, o.id DESC
LIMIT $6 OFFSET $7`, q.Status, q.Search, q.StoreID, q.VendorID, q.Date, q.Limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item model.AdminGlobalOrder
		if err := rows.Scan(
			&item.ID, &item.StoreID, &item.StoreName, &item.CustomerID,
			&item.CustomerName, &item.Quantity, &item.TotalAmount, &item.Status, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return page, nil
}

func (r *adminGlobalRepository) ListCustomers(ctx context.Context, q repository.AdminGlobalListQuery) (*repository.AdminCustomerPage, error) {
	page := &repository.AdminCustomerPage{
		Items: []model.AdminCustomer{},
		Page:  q.Page,
		Limit: q.Limit,
	}
	customerWhere := `
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
JOIN roles role ON role.id = ur.role_id AND role.code = 'customer'
WHERE u.deleted_at IS NULL AND u.status <> 'deleted'`
	if err := r.pool.QueryRow(ctx, `
SELECT COUNT(*)::int,
       COUNT(*) FILTER (WHERE u.status = 'active')::int,
       COUNT(*) FILTER (WHERE u.status = 'suspended')::int
`+customerWhere).Scan(&page.Summary.Total, &page.Summary.Active, &page.Summary.Suspended); err != nil {
		return nil, err
	}

	where := customerWhere + `
  AND ($1 = '' OR u.status::text = $1)
  AND ($2 = '' OR COALESCE(u.full_name, '') ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR COALESCE(u.phone, '') ILIKE '%' || $2 || '%' ESCAPE E'\\')`
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) `+where, q.Status, q.Search).Scan(&page.Total); err != nil {
		return nil, err
	}
	offset := (q.Page - 1) * q.Limit
	rows, err := r.pool.Query(ctx, `
SELECT u.public_id::text, COALESCE(u.full_name, ''), COALESCE(u.phone, ''),
       u.status::text, COUNT(DISTINCT o.id)::int,
       COALESCE(SUM(o.total_amount) FILTER (WHERE o.status IN ('paid', 'ready', 'completed', 'no_show')), 0)::bigint,
       u.created_at,
       (u.status='active'),
       COUNT(DISTINCT o.id) FILTER (WHERE o.status IN ('pending_payment','paid','ready'))::int,
       COALESCE(SUM(o.total_amount) FILTER (WHERE o.status NOT IN ('cancelled','expired')),0)::bigint
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
JOIN roles role ON role.id = ur.role_id AND role.code = 'customer'
LEFT JOIN orders o ON o.user_id = u.id
WHERE u.deleted_at IS NULL AND u.status <> 'deleted'
  AND ($1 = '' OR u.status::text = $1)
  AND ($2 = '' OR COALESCE(u.full_name, '') ILIKE '%' || $2 || '%' ESCAPE E'\\'
       OR COALESCE(u.phone, '') ILIKE '%' || $2 || '%' ESCAPE E'\\')
GROUP BY u.id, u.public_id, u.full_name, u.phone, u.status, u.created_at
ORDER BY u.created_at DESC, u.id DESC
LIMIT $3 OFFSET $4`, q.Status, q.Search, q.Limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item model.AdminCustomer
		if err := rows.Scan(
			&item.ID, &item.Name, &item.Phone, &item.Status,
			&item.TotalOrders, &item.TotalSpent, &item.CreatedAt,
			&item.IsActive, &item.ActiveReservationsCount, &item.ReservationValue,
		); err != nil {
			return nil, err
		}
		item.RegisteredAt = item.CreatedAt
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return page, nil
}

func (r *adminGlobalRepository) GetOrder(ctx context.Context, id string) (*model.AdminOrderDetail, error) {
	var item model.AdminOrderDetail
	err := r.pool.QueryRow(ctx, `
SELECT o.public_id::text, o.status::text,
       (SELECT off.public_id::text FROM order_items first_oi JOIN offers off ON off.id=first_oi.offer_id
        WHERE first_oi.order_id=o.id ORDER BY first_oi.id LIMIT 1),
       (SELECT first_oi.title_snapshot FROM order_items first_oi WHERE first_oi.order_id=o.id ORDER BY first_oi.id LIMIT 1),
       (SELECT first_oi.quantity FROM order_items first_oi WHERE first_oi.order_id=o.id ORDER BY first_oi.id LIMIT 1),
       s.public_id::text, s.name, v.public_id::text, v.business_name,
       COALESCE(owner.full_name, ''),
       (SELECT first_oi.unit_price FROM order_items first_oi WHERE first_oi.order_id=o.id ORDER BY first_oi.id LIMIT 1),
       (SELECT COALESCE(SUM(first_oi.unit_original_price*first_oi.quantity),0) FROM order_items first_oi WHERE first_oi.order_id=o.id),
       o.total_amount, p.status::text, u.public_id::text, COALESCE(u.full_name, ''), o.created_at,
       (SELECT MIN(off.cancellation_deadline) FROM order_items oi2 JOIN offers off ON off.id=oi2.offer_id
        WHERE oi2.order_id=o.id)
FROM orders o
JOIN users u ON u.id = o.user_id
JOIN stores s ON s.id = o.store_id
JOIN vendors v ON v.id = s.vendor_id
JOIN users owner ON owner.id = v.owner_user_id
LEFT JOIN LATERAL (
  SELECT status FROM payments WHERE order_id = o.id ORDER BY created_at DESC LIMIT 1
) p ON true
WHERE o.public_id = $1::uuid`, id).Scan(
		&item.ID, &item.Status, &item.OfferID, &item.OfferTitle,
		&item.Quantity, &item.StoreID, &item.StoreName, &item.VendorID,
		&item.VendorName, &item.VendorOwnerName, &item.UnitPrice, &item.OriginalTotal,
		&item.FinalTotal, &item.PaymentStatus, &item.CustomerID, &item.CustomerName, &item.CreatedAt,
		&item.CancelDeadline,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminGlobalNotFound
	}
	if err != nil {
		return nil, err
	}
	switch item.Status {
	case "pending_payment", "paid":
		item.DeliveryStatus = "pending"
	case "ready":
		item.DeliveryStatus = "ready_for_pickup"
	case "completed":
		item.DeliveryStatus = "delivered"
	default:
		item.DeliveryStatus = "not_delivered"
	}
	rows, err := r.pool.Query(ctx, `
SELECT off.public_id::text, oi.title_snapshot, oi.quantity, oi.unit_price, oi.unit_original_price
FROM order_items oi JOIN offers off ON off.id=oi.offer_id
WHERE oi.order_id=(SELECT id FROM orders WHERE public_id=$1::uuid)
ORDER BY oi.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	item.Items = make([]model.AdminOrderDetailItem, 0)
	for rows.Next() {
		var row model.AdminOrderDetailItem
		if err := rows.Scan(&row.OfferID, &row.Title, &row.Quantity, &row.UnitPrice, &row.UnitOriginalPrice); err != nil {
			return nil, err
		}
		item.Items = append(item.Items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *adminGlobalRepository) GetCustomer(ctx context.Context, id string) (*model.AdminCustomerProfile, error) {
	var item model.AdminCustomerProfile
	err := r.pool.QueryRow(ctx, `
SELECT u.public_id::text, COALESCE(u.full_name, ''), COALESCE(u.phone, ''), u.avatar_url,
       u.status::text, u.created_at, u.last_login_at, u.no_show_count, u.penalty_until,
       COUNT(o.id)::int,
       COUNT(o.id) FILTER (WHERE o.status = 'completed')::int,
       COUNT(o.id) FILTER (WHERE o.status IN ('cancelled', 'expired'))::int,
       COALESCE(SUM(o.total_amount) FILTER (WHERE o.status IN ('paid', 'ready', 'completed', 'no_show')), 0)::bigint
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
JOIN roles role ON role.id = ur.role_id AND role.code = 'customer'
LEFT JOIN orders o ON o.user_id = u.id
WHERE u.public_id = $1::uuid AND u.deleted_at IS NULL AND u.status <> 'deleted'
GROUP BY u.id, u.public_id, u.full_name, u.phone, u.avatar_url, u.status,
         u.created_at, u.last_login_at, u.no_show_count, u.penalty_until`, id).Scan(
		&item.ID, &item.Name, &item.Phone, &item.AvatarURL, &item.Status,
		&item.RegisteredAt, &item.LastLoginAt, &item.NoShowCount, &item.PenaltyUntil,
		&item.OrderCount, &item.CompletedCount, &item.CancelledCount, &item.TotalSpent,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminGlobalNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *adminGlobalRepository) ListCustomerOrders(ctx context.Context, id, search, status string, page, limit int) (*repository.AdminOrderPage, error) {
	pageResult := &repository.AdminOrderPage{Items: []model.AdminGlobalOrder{}, Page: page, Limit: limit}
	statusClause := status
	var customerExists bool
	if err := r.pool.QueryRow(ctx, `
SELECT EXISTS (
 SELECT 1 FROM users u JOIN user_roles ur ON ur.user_id=u.id
 JOIN roles role ON role.id=ur.role_id AND role.code='customer'
 WHERE u.public_id=$1::uuid AND u.deleted_at IS NULL AND u.status<> 'deleted'
)`, id).Scan(&customerExists); err != nil {
		return nil, err
	}
	if !customerExists {
		return nil, repository.ErrAdminGlobalNotFound
	}
	err := r.pool.QueryRow(ctx, `
SELECT COUNT(DISTINCT o.id)::int
FROM orders o
JOIN users u ON u.id = o.user_id
JOIN stores s ON s.id = o.store_id
WHERE u.public_id = $1::uuid
  AND ($2 = '' OR (CASE WHEN $2 = 'active'
       THEN o.status IN ('pending_payment', 'paid', 'ready')
       ELSE o.status::text = $2 END))
  AND ($3 = '' OR s.name ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR o.public_id::text ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR COALESCE(u.full_name, '') ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR COALESCE(u.phone, '') ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id=o.id AND oi.title_snapshot ILIKE '%'||$3||'%' ESCAPE E'\\'))`,
		id, statusClause, search).Scan(&pageResult.Total)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminGlobalNotFound
	}
	if err != nil {
		return nil, err
	}
	offset := (page - 1) * limit
	rows, err := r.pool.Query(ctx, `
SELECT o.public_id::text, s.public_id::text, s.name, u.public_id::text,
       COALESCE(NULLIF(u.full_name, ''), u.phone, ''),
       COALESCE(SUM(oi.quantity), 0)::int, o.total_amount, o.status::text, o.created_at
FROM orders o
JOIN users u ON u.id = o.user_id
JOIN stores s ON s.id = o.store_id
LEFT JOIN order_items oi ON oi.order_id = o.id
WHERE u.public_id = $1::uuid
  AND ($2 = '' OR (CASE WHEN $2 = 'active'
       THEN o.status IN ('pending_payment', 'paid', 'ready')
       ELSE o.status::text = $2 END))
  AND ($3 = '' OR s.name ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR o.public_id::text ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR COALESCE(u.full_name, '') ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR COALESCE(u.phone, '') ILIKE '%' || $3 || '%' ESCAPE E'\\'
       OR EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id=o.id AND oi.title_snapshot ILIKE '%'||$3||'%' ESCAPE E'\\'))
GROUP BY o.id, o.public_id, s.public_id, s.name, u.public_id, u.full_name, u.phone,
         o.total_amount, o.status, o.created_at
ORDER BY o.created_at DESC, o.id DESC
LIMIT $4 OFFSET $5`, id, statusClause, search, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item model.AdminGlobalOrder
		if err := rows.Scan(&item.ID, &item.StoreID, &item.StoreName, &item.CustomerID,
			&item.CustomerName, &item.Quantity, &item.TotalAmount, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		pageResult.Items = append(pageResult.Items, item)
	}
	return pageResult, rows.Err()
}
