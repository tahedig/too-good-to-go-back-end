package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type adminPanelRepository struct{ pool *pgxpool.Pool }

func NewAdminPanelRepository(pool *pgxpool.Pool) repository.AdminPanelRepository {
	return &adminPanelRepository{pool: pool}
}

func (r *adminPanelRepository) ListPlans(ctx context.Context, page, limit int) ([]model.AdminPlan, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM subscription_plans`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT id, code, name_fa, description, monthly_price, commission_rate, max_stores,
       max_active_offers, duration_days, is_active, created_at, updated_at
FROM subscription_plans ORDER BY id LIMIT $1 OFFSET $2`, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.AdminPlan, 0)
	for rows.Next() {
		var item model.AdminPlan
		if err := rows.Scan(&item.ID, &item.Code, &item.NameFa, &item.Description, &item.MonthlyPrice,
			&item.CommissionRate, &item.MaxStores, &item.MaxActiveOffers, &item.DurationDays, &item.IsActive,
			&item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *adminPanelRepository) SavePlan(ctx context.Context, item model.AdminPlan, audit model.AdminAudit) (*model.AdminPlan, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if item.ID == 0 {
		err = tx.QueryRow(ctx, `
INSERT INTO subscription_plans (code,name_fa,description,monthly_price,commission_rate,max_stores,max_active_offers,duration_days,is_active)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
RETURNING id,created_at,updated_at`, item.Code, item.NameFa, item.Description, item.MonthlyPrice, item.CommissionRate,
			item.MaxStores, item.MaxActiveOffers, item.DurationDays, item.IsActive).Scan(&item.ID, &item.CreatedAt, &item.UpdatedAt)
	} else {
		err = tx.QueryRow(ctx, `
UPDATE subscription_plans SET code=$2,name_fa=$3,description=$4,monthly_price=$5,commission_rate=$6,
       max_stores=$7,max_active_offers=$8,duration_days=$9,is_active=$10
WHERE id=$1 RETURNING created_at,updated_at`, item.ID, item.Code, item.NameFa, item.Description, item.MonthlyPrice,
			item.CommissionRate, item.MaxStores, item.MaxActiveOffers, item.DurationDays, item.IsActive).Scan(&item.CreatedAt, &item.UpdatedAt)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminPanelNotFound
	}
	if err != nil {
		return nil, err
	}
	audit.EntityID = fmt.Sprint(item.ID)
	if err := insertAdminAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *adminPanelRepository) ListSubscriptions(ctx context.Context, status string, page, limit int) ([]model.AdminSubscription, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM vendor_subscriptions WHERE ($1='' OR status::text=$1)`, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT vs.public_id::text, v.business_name, sp.code, sp.name_fa, vs.status::text, vs.price_paid,
       vs.starts_at, vs.ends_at, vs.review_note, vs.created_at
FROM vendor_subscriptions vs JOIN vendors v ON v.id=vs.vendor_id
JOIN subscription_plans sp ON sp.id=vs.plan_id
WHERE ($1='' OR vs.status::text=$1)
ORDER BY vs.created_at DESC, vs.id DESC LIMIT $2 OFFSET $3`, status, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.AdminSubscription, 0)
	for rows.Next() {
		var item model.AdminSubscription
		if err := rows.Scan(&item.ID, &item.VendorName, &item.PlanCode, &item.PlanName, &item.Status, &item.PricePaid,
			&item.StartsAt, &item.EndsAt, &item.ReviewNote, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *adminPanelRepository) ReviewSubscription(ctx context.Context, id, status, note string, audit model.AdminAudit) (*model.AdminSubscription, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var internalID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM vendor_subscriptions WHERE public_id=$1::uuid AND status='pending_review' FOR UPDATE`, id).Scan(&internalID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, repository.ErrAdminPanelNotFound
		}
		return nil, err
	}
	if status == "active" {
		if _, err := tx.Exec(ctx, `UPDATE vendor_subscriptions SET status='expired' WHERE vendor_id=(SELECT vendor_id FROM vendor_subscriptions WHERE id=$1) AND status='active'`, internalID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `
UPDATE vendor_subscriptions SET status=$2::subscription_status, reviewed_by=$3, reviewed_at=now(),
       review_note=NULLIF($4,''), starts_at=CASE WHEN $2='active' THEN now() ELSE starts_at END,
       ends_at=CASE WHEN $2='active' THEN now() + make_interval(days => (SELECT duration_days FROM subscription_plans WHERE id=plan_id)) ELSE ends_at END
WHERE id=$1`, internalID, status, audit.AdminUserID, note); err != nil {
		return nil, err
	}
	if err := insertAdminAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	item, err := scanSubscription(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
}

func scanSubscription(ctx context.Context, tx pgx.Tx, id string) (*model.AdminSubscription, error) {
	var item model.AdminSubscription
	err := tx.QueryRow(ctx, `
SELECT vs.public_id::text, v.business_name, sp.code, sp.name_fa, vs.status::text, vs.price_paid,
       vs.starts_at, vs.ends_at, vs.review_note, vs.created_at
FROM vendor_subscriptions vs JOIN vendors v ON v.id=vs.vendor_id
JOIN subscription_plans sp ON sp.id=vs.plan_id WHERE vs.public_id=$1::uuid`, id).Scan(
		&item.ID, &item.VendorName, &item.PlanCode, &item.PlanName, &item.Status, &item.PricePaid,
		&item.StartsAt, &item.EndsAt, &item.ReviewNote, &item.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminPanelNotFound
	}
	return &item, err
}

func (r *adminPanelRepository) GetFinanceOverview(ctx context.Context, period string) (*model.AdminFinanceOverview, error) {
	var item model.AdminFinanceOverview
	err := r.pool.QueryRow(ctx, `
SELECT COALESCE(sum(items_total),0), COALESCE(sum(commission_amount),0), COALESCE(sum(vendor_payout),0), count(*)
FROM orders WHERE status='completed'`).Scan(&item.GrossRevenue, &item.PlatformCommission, &item.VendorPayouts, &item.CompletedOrders)
	if err != nil {
		return nil, err
	}
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM payout_requests WHERE status='pending'`).Scan(&item.PendingSettlements); err != nil {
		return nil, err
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM vendor_subscriptions WHERE status='active'`).Scan(&item.ActiveSubscriptions); err != nil {
		return nil, err
	}
	report, err := r.GetFinanceReport(ctx, period)
	if err != nil {
		return nil, err
	}
	item.Period = report.Period
	item.DailyRevenue = report.DailyRevenue
	return &item, nil
}

func (r *adminPanelRepository) GetFinanceReport(ctx context.Context, period string) (*model.AdminFinanceReport, error) {
	days := 30
	switch period {
	case "week":
		days = 7
	case "quarter":
		days = 90
	}
	report := &model.AdminFinanceReport{Period: period, DailyRevenue: []model.AdminFinanceDaily{}}
	err := r.pool.QueryRow(ctx, `
SELECT COALESCE(sum(total_amount),0), COALESCE(sum(commission_amount),0)
FROM orders
WHERE status IN ('paid','ready','completed','no_show')
  AND created_at >= ((now() AT TIME ZONE 'Asia/Tehran')::date - $1::int)::timestamp AT TIME ZONE 'Asia/Tehran'`,
		days).Scan(&report.GrossSales, &report.PlatformCommission)
	if err != nil {
		return nil, err
	}
	if err := r.pool.QueryRow(ctx, `
SELECT COALESCE(sum(amount),0) FROM refunds r JOIN payments p ON p.id=r.payment_id
WHERE r.status='succeeded' AND r.created_at >= now() - make_interval(days => $1)`, days).Scan(&report.Refunds); err != nil {
		return nil, err
	}
	if err := r.pool.QueryRow(ctx, `
SELECT COALESCE(sum(amount) FILTER (WHERE status='paid'),0),
       COALESCE(sum(amount) FILTER (WHERE status='pending'),0)
FROM payout_requests WHERE created_at >= now() - make_interval(days => $1)`, days).Scan(&report.PayoutsPaid, &report.PayoutsPending); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
WITH days AS (
  SELECT generate_series(
    ((now() AT TIME ZONE 'Asia/Tehran')::date - $1::int),
    (now() AT TIME ZONE 'Asia/Tehran')::date,
    '1 day'::interval
  )::date AS day
)
SELECT d.day::text,
       COALESCE(sum(o.total_amount) FILTER (WHERE o.status IN ('paid','ready','completed','no_show')),0)::bigint,
       COALESCE(sum(o.commission_amount) FILTER (WHERE o.status IN ('paid','ready','completed','no_show')),0)::bigint
FROM days d
LEFT JOIN orders o ON (o.created_at AT TIME ZONE 'Asia/Tehran')::date=d.day
GROUP BY d.day ORDER BY d.day`, days-1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var day model.AdminFinanceDaily
		if err := rows.Scan(&day.Date, &day.GrossSales, &day.Commission); err != nil {
			return nil, err
		}
		report.DailyRevenue = append(report.DailyRevenue, day)
	}
	return report, rows.Err()
}

func (r *adminPanelRepository) ListTransactions(ctx context.Context, search string, page, limit int) ([]model.AdminTransaction, int, error) {
	const unionSQL = `
WITH transactions AS (
 SELECT p.id::text AS id, 'payment'::text AS type, p.amount,
        COALESCE(p.provider_ref, p.authority, p.id::text) AS reference,
        p.status::text AS status, COALESCE(u.full_name,'') AS customer_name,
        s.name AS store_name, COALESCE(p.paid_at,p.created_at) AS created_at
 FROM payments p JOIN orders o ON o.id=p.order_id JOIN users u ON u.id=o.user_id
 JOIN stores s ON s.id=o.store_id
 UNION ALL
 SELECT r.id::text, 'refund', r.amount, COALESCE(r.provider_ref,r.reason),
        r.status::text, COALESCE(u.full_name,''), s.name, r.created_at
 FROM refunds r JOIN orders o ON o.id=r.order_id JOIN users u ON u.id=o.user_id
 JOIN stores s ON s.id=o.store_id
 UNION ALL
 SELECT p.public_id::text, 'payout', p.amount, COALESCE(p.bank_reference,p.public_id::text),
        p.status::text, '', COALESCE(s.name,v.business_name), COALESCE(p.paid_at,p.created_at)
 FROM payout_requests p JOIN vendors v ON v.id=p.vendor_id
 LEFT JOIN stores s ON s.id=p.store_id
 WHERE p.status='paid'
 UNION ALL
 SELECT vs.public_id::text, 'subscription', vs.price_paid, sp.code,
        vs.status::text, COALESCE(owner.full_name,''), v.business_name,
        COALESCE(vs.starts_at,vs.created_at)
 FROM vendor_subscriptions vs JOIN subscription_plans sp ON sp.id=vs.plan_id
 JOIN vendors v ON v.id=vs.vendor_id JOIN users owner ON owner.id=v.owner_user_id
 WHERE vs.status='active'
)
`
	var total int
	if err := r.pool.QueryRow(ctx, unionSQL+`
SELECT count(*) FROM transactions t
WHERE ($1='' OR t.id ILIKE '%'||$1||'%' OR t.type ILIKE '%'||$1||'%' OR t.reference ILIKE '%'||$1||'%' OR t.customer_name ILIKE '%'||$1||'%' OR t.store_name ILIKE '%'||$1||'%')`, search).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, unionSQL+`
SELECT id,type,amount,reference,status,customer_name,store_name,created_at
FROM transactions t
WHERE ($1='' OR t.id ILIKE '%'||$1||'%' OR t.type ILIKE '%'||$1||'%' OR t.reference ILIKE '%'||$1||'%' OR t.customer_name ILIKE '%'||$1||'%' OR t.store_name ILIKE '%'||$1||'%')
ORDER BY created_at DESC LIMIT $2 OFFSET $3`, search, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.AdminTransaction, 0)
	for rows.Next() {
		var item model.AdminTransaction
		if err := rows.Scan(&item.ID, &item.Type, &item.Amount, &item.Reference, &item.Status,
			&item.CustomerName, &item.StoreName, &item.CompletedAt); err != nil {
			return nil, 0, err
		}
		item.TotalAmount = item.Amount
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *adminPanelRepository) ListSettlements(ctx context.Context, status string, page, limit int) ([]model.AdminSettlement, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM payout_requests WHERE ($1='' OR status::text=$1)`, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT p.public_id::text, v.business_name, s.name, p.amount, p.status::text, p.iban, p.bank_reference,
       p.rejection_reason, p.created_at, p.reviewed_at, p.paid_at
FROM payout_requests p JOIN vendors v ON v.id=p.vendor_id LEFT JOIN stores s ON s.id=p.store_id
WHERE ($1='' OR p.status::text=$1)
ORDER BY p.created_at DESC,p.id DESC LIMIT $2 OFFSET $3`, status, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.AdminSettlement, 0)
	for rows.Next() {
		var item model.AdminSettlement
		if err := rows.Scan(&item.ID, &item.VendorName, &item.StoreName, &item.Amount, &item.Status, &item.IBAN,
			&item.BankReference, &item.RejectionReason, &item.CreatedAt, &item.ReviewedAt, &item.PaidAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *adminPanelRepository) ReviewSettlement(ctx context.Context, id, status, bankReference, reason string, audit model.AdminAudit) (*model.AdminSettlement, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
UPDATE payout_requests SET status=$2::payout_status, reviewed_by=$3, reviewed_at=now(),
       bank_reference=COALESCE(NULLIF($4,''),bank_reference),
       rejection_reason=CASE WHEN $2='rejected' THEN NULLIF($5,'') ELSE rejection_reason END,
       paid_at=CASE WHEN $2='paid' THEN now() ELSE paid_at END
WHERE public_id=$1::uuid AND (($2 IN ('approved','rejected') AND status='pending') OR ($2='paid' AND status='approved'))`,
		id, status, audit.AdminUserID, bankReference, reason)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, repository.ErrAdminPanelNotFound
	}
	if err := insertAdminAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	item, err := scanSettlement(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
}

func scanSettlement(ctx context.Context, tx pgx.Tx, id string) (*model.AdminSettlement, error) {
	var item model.AdminSettlement
	err := tx.QueryRow(ctx, `
SELECT p.public_id::text,v.business_name,s.name,p.amount,p.status::text,p.iban,p.bank_reference,
       p.rejection_reason,p.created_at,p.reviewed_at,p.paid_at
FROM payout_requests p JOIN vendors v ON v.id=p.vendor_id LEFT JOIN stores s ON s.id=p.store_id
WHERE p.public_id=$1::uuid`, id).Scan(&item.ID, &item.VendorName, &item.StoreName, &item.Amount, &item.Status, &item.IBAN,
		&item.BankReference, &item.RejectionReason, &item.CreatedAt, &item.ReviewedAt, &item.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminPanelNotFound
	}
	return &item, err
}

func (r *adminPanelRepository) GetCommission(ctx context.Context) (*model.AdminCommission, error) {
	var item model.AdminCommission
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE((value #>> '{}')::numeric,15) FROM platform_settings WHERE key='commission_default_percent'`).Scan(&item.DefaultRate); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		item.DefaultRate = 15
	}
	rows, err := r.pool.Query(ctx, `
SELECT o.category_id, c.name_fa, o.commission_rate, o.updated_at
FROM category_commission_overrides o JOIN categories c ON c.id=o.category_id ORDER BY c.sort_order,c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	item.Categories = make([]model.AdminCategoryRate, 0)
	for rows.Next() {
		var row model.AdminCategoryRate
		if err := rows.Scan(&row.CategoryID, &row.Name, &row.Rate, &row.UpdatedAt); err != nil {
			return nil, err
		}
		item.Categories = append(item.Categories, row)
	}
	return &item, rows.Err()
}

func (r *adminPanelRepository) SetCommission(ctx context.Context, defaultRate *float64, categoryID *int16, rate *float64, audit model.AdminAudit) (*model.AdminCommission, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if defaultRate != nil {
		tag, execErr := tx.Exec(ctx, `UPDATE platform_settings SET value=to_jsonb($1::numeric),updated_by=$2 WHERE key='commission_default_percent'`, *defaultRate, audit.AdminUserID)
		if execErr != nil {
			return nil, execErr
		}
		if tag.RowsAffected() == 0 {
			return nil, repository.ErrAdminPanelNotFound
		}
	}
	if categoryID != nil && rate != nil {
		_, err = tx.Exec(ctx, `INSERT INTO category_commission_overrides(category_id,commission_rate,updated_by)
VALUES($1,$2,$3) ON CONFLICT(category_id) DO UPDATE SET commission_rate=EXCLUDED.commission_rate,updated_by=EXCLUDED.updated_by`,
			*categoryID, *rate, audit.AdminUserID)
		if err != nil {
			return nil, err
		}
	}
	if err := insertAdminAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetCommission(ctx)
}

func (r *adminPanelRepository) ListTickets(ctx context.Context, status string, page, limit int) ([]model.AdminTicket, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM support_tickets WHERE ($1='' OR status::text=$1)`, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT t.public_id::text, COALESCE(u.full_name,''), t.subject,t.body,t.status::text,t.created_at,t.updated_at
FROM support_tickets t JOIN users u ON u.id=t.user_id
WHERE ($1='' OR t.status::text=$1) ORDER BY t.created_at DESC,t.id DESC LIMIT $2 OFFSET $3`, status, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.AdminTicket, 0)
	for rows.Next() {
		var item model.AdminTicket
		if err := rows.Scan(&item.ID, &item.UserName, &item.Subject, &item.Body, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *adminPanelRepository) GetTicket(ctx context.Context, id string) (*model.AdminTicket, error) {
	var item model.AdminTicket
	err := r.pool.QueryRow(ctx, `
SELECT t.public_id::text,COALESCE(u.full_name,''),t.subject,t.body,t.status::text,t.created_at,t.updated_at
FROM support_tickets t JOIN users u ON u.id=t.user_id WHERE t.public_id=$1::uuid`, id).Scan(
		&item.ID, &item.UserName, &item.Subject, &item.Body, &item.Status, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminPanelNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT COALESCE(u.full_name,''),m.author_type::text,m.body,m.created_at
FROM support_ticket_messages m JOIN users u ON u.id=m.author_user_id
JOIN support_tickets t ON t.id=m.ticket_id WHERE t.public_id=$1::uuid ORDER BY m.created_at,m.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	item.Messages = make([]model.AdminTicketMessage, 0)
	for rows.Next() {
		var message model.AdminTicketMessage
		if err := rows.Scan(&message.AuthorName, &message.AuthorType, &message.Body, &message.CreatedAt); err != nil {
			return nil, err
		}
		item.Messages = append(item.Messages, message)
	}
	return &item, rows.Err()
}

func (r *adminPanelRepository) UpdateTicket(ctx context.Context, id, status, message string, audit model.AdminAudit) (*model.AdminTicket, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var internalID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM support_tickets WHERE public_id=$1::uuid FOR UPDATE`, id).Scan(&internalID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, repository.ErrAdminPanelNotFound
		}
		return nil, err
	}
	if status != "" {
		tag, err := tx.Exec(ctx, `UPDATE support_tickets SET status=$2::ticket_status,resolved_at=CASE WHEN $2='resolved' THEN now() ELSE NULL END WHERE id=$1`, internalID, status)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, repository.ErrAdminPanelNotFound
		}
	}
	if message != "" {
		if _, err := tx.Exec(ctx, `INSERT INTO support_ticket_messages(ticket_id,author_user_id,author_type,body) VALUES($1,$2,'admin',$3)`, internalID, audit.AdminUserID, message); err != nil {
			return nil, err
		}
	}
	if err := insertAdminAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetTicket(ctx, id)
}

func (r *adminPanelRepository) ListSettings(ctx context.Context) ([]model.AdminSetting, error) {
	rows, err := r.pool.Query(ctx, `SELECT key,value,description,updated_at FROM platform_settings ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.AdminSetting, 0)
	for rows.Next() {
		var item model.AdminSetting
		var raw []byte
		if err := rows.Scan(&item.Key, &raw, &item.Description, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item.Value); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *adminPanelRepository) UpdateSetting(ctx context.Context, key string, value json.RawMessage, audit model.AdminAudit) (*model.AdminSetting, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var item model.AdminSetting
	var raw []byte
	err = tx.QueryRow(ctx, `UPDATE platform_settings SET value=$2::jsonb,updated_by=$3 WHERE key=$1 RETURNING key,value,description,updated_at`, key, []byte(value), audit.AdminUserID).Scan(
		&item.Key, &raw, &item.Description, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrAdminPanelNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &item.Value); err != nil {
		return nil, err
	}
	if err := insertAdminAudit(ctx, tx, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *adminPanelRepository) ListActivity(ctx context.Context, page, limit int) ([]model.AdminActivity, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM admin_activity_log`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT l.public_id::text,COALESCE(u.full_name,''),l.action,l.entity_type,l.entity_id,l.details,l.ip,l.request_id,l.created_at
FROM admin_activity_log l JOIN users u ON u.id=l.admin_user_id
ORDER BY l.created_at DESC,l.id DESC LIMIT $1 OFFSET $2`, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.AdminActivity, 0)
	for rows.Next() {
		var item model.AdminActivity
		var raw []byte
		if err := rows.Scan(&item.ID, &item.AdminName, &item.Action, &item.EntityType, &item.EntityID, &raw, &item.IP, &item.RequestID, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal(raw, &item.Details); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func insertAdminAudit(ctx context.Context, tx pgx.Tx, audit model.AdminAudit) error {
	details := audit.Details
	if details == nil {
		details = map[string]any{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO admin_activity_log(admin_user_id,action,entity_type,entity_id,details,ip,user_agent,request_id)
VALUES($1,$2,$3,$4,$5::jsonb,NULLIF($6,''),NULLIF($7,''),NULLIF($8,''))`,
		audit.AdminUserID, audit.Action, audit.EntityType, audit.EntityID, raw, audit.IP, audit.UserAgent, audit.RequestID)
	return err
}
