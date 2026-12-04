package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/pkg/security"
)

type vendorFinanceRepository struct {
	pool *pgxpool.Pool
}

// NewVendorFinanceRepository creates a PostgreSQL-backed VendorFinanceRepository.
func NewVendorFinanceRepository(pool *pgxpool.Pool) repository.VendorFinanceRepository {
	return &vendorFinanceRepository{pool: pool}
}

func (r *vendorFinanceRepository) resolveVendor(ctx context.Context, vendorUserID, storePublicID string) (vendorID, userID int64, storeID *int64, err error) {
	if !security.IsID(vendorUserID) {
		return 0, 0, nil, repository.ErrVendorNotFound
	}
	err = r.pool.QueryRow(ctx, `
		SELECT v.id, u.id
		FROM vendors v
		JOIN users u ON u.id = v.user_id
		WHERE u.public_id = $1::uuid`, vendorUserID,
	).Scan(&vendorID, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil, repository.ErrVendorNotFound
	}
	if err != nil {
		return 0, 0, nil, fmt.Errorf("resolve vendor: %w", err)
	}

	if storePublicID != "" {
		if !security.IsID(storePublicID) {
			return 0, 0, nil, repository.ErrStoreNotFound
		}
		var sid int64
		err = r.pool.QueryRow(ctx, `
			SELECT id FROM stores
			WHERE public_id = $1::uuid AND vendor_id = $2 AND deleted_at IS NULL`,
			storePublicID, vendorID,
		).Scan(&sid)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, nil, repository.ErrStoreNotFound
		}
		if err != nil {
			return 0, 0, nil, fmt.Errorf("resolve vendor store: %w", err)
		}
		storeID = &sid
	}
	return vendorID, userID, storeID, nil
}

func (r *vendorFinanceRepository) GetOverview(ctx context.Context, vendorUserID, storePublicID string) (*model.VendorFinanceOverview, error) {
	vendorID, _, storeID, err := r.resolveVendor(ctx, vendorUserID, storePublicID)
	if err != nil {
		return nil, err
	}
	return r.loadOverview(ctx, r.pool, vendorID, storeID)
}

type financeQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *vendorFinanceRepository) loadOverview(ctx context.Context, q financeQuerier, vendorID int64, storeID *int64) (*model.VendorFinanceOverview, error) {
	var ov model.VendorFinanceOverview
	err := q.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(o.total_amount) FILTER (WHERE o.status = 'completed'), 0)::bigint,
			COALESCE(SUM(o.commission_amount) FILTER (WHERE o.status = 'completed'), 0)::bigint,
			COALESCE(SUM(o.vendor_payout) FILTER (WHERE o.status = 'completed'), 0)::bigint
		FROM orders o
		JOIN stores s ON s.id = o.store_id
		WHERE s.vendor_id = $1 AND s.deleted_at IS NULL
		  AND ($2::bigint IS NULL OR o.store_id = $2)`,
		vendorID, storeID,
	).Scan(&ov.GrossRevenue, &ov.Commission, &ov.NetRevenue)
	if err != nil {
		return nil, fmt.Errorf("load revenue totals: %w", err)
	}

	err = q.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(amount) FILTER (WHERE status = 'paid'), 0)::bigint,
			COALESCE(SUM(amount) FILTER (WHERE status IN ('pending', 'approved')), 0)::bigint
		FROM payout_requests
		WHERE vendor_id = $1
		  AND ($2::bigint IS NULL OR store_id = $2)`,
		vendorID, storeID,
	).Scan(&ov.PaidAmount, &ov.PendingPayout)
	if err != nil {
		return nil, fmt.Errorf("load payout totals: %w", err)
	}

	ov.AvailableBalance = ov.NetRevenue - ov.PaidAmount - ov.PendingPayout
	if ov.AvailableBalance < 0 {
		ov.AvailableBalance = 0
	}

	activeSub, err := loadActiveSubscription(ctx, q, vendorID)
	if err != nil {
		return nil, err
	}
	ov.ActiveSub = activeSub

	var plan model.SubscriptionPlan
	if activeSub != nil {
		err = q.QueryRow(ctx, `
			SELECT id, code, name_fa, monthly_price, commission_rate::float8, max_stores, max_active_offers, duration_days, is_active
			FROM subscription_plans WHERE id = $1`, activeSub.PlanID,
		).Scan(&plan.ID, &plan.Code, &plan.NameFa, &plan.MonthlyPrice, &plan.CommissionRate, &plan.MaxStores, &plan.MaxActiveOffers, &plan.DurationDays, &plan.IsActive)
	} else {
		err = q.QueryRow(ctx, `
			SELECT id, code, name_fa, monthly_price, commission_rate::float8, max_stores, max_active_offers, duration_days, is_active
			FROM subscription_plans WHERE code = 'basic' LIMIT 1`,
		).Scan(&plan.ID, &plan.Code, &plan.NameFa, &plan.MonthlyPrice, &plan.CommissionRate, &plan.MaxStores, &plan.MaxActiveOffers, &plan.DurationDays, &plan.IsActive)
	}
	if err == nil {
		ov.CurrentPlan = &plan
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("load current plan: %w", err)
	}

	return &ov, nil
}

func loadActiveSubscription(ctx context.Context, q financeQuerier, vendorID int64) (*model.VendorSubscription, error) {
	var sub model.VendorSubscription
	err := q.QueryRow(ctx, `
		SELECT vs.public_id::text, vs.plan_id, sp.code, sp.name_fa, sp.commission_rate::float8,
		       vs.status::text, vs.price_paid, vs.starts_at, vs.ends_at, COALESCE(vs.review_note, ''), vs.created_at
		FROM vendor_subscriptions vs
		JOIN subscription_plans sp ON sp.id = vs.plan_id
		WHERE vs.vendor_id = $1 AND vs.status = 'active'
		ORDER BY vs.created_at DESC
		LIMIT 1`, vendorID,
	).Scan(&sub.ID, &sub.PlanID, &sub.PlanCode, &sub.PlanNameFa, &sub.CommissionRate,
		&sub.Status, &sub.PricePaid, &sub.StartsAt, &sub.EndsAt, &sub.ReviewNote, &sub.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load active subscription: %w", err)
	}
	return &sub, nil
}

func (r *vendorFinanceRepository) ListTransactions(ctx context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorTransactionPage, error) {
	vendorID, _, storeID, err := r.resolveVendor(ctx, vendorUserID, filter.StorePublicID)
	if err != nil {
		return nil, err
	}

	page, limit := normalizePageLimit(filter.Page, filter.Limit)
	offset := (page - 1) * limit

	var total int
	err = r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM orders o
		JOIN stores s ON s.id = o.store_id
		WHERE s.vendor_id = $1 AND s.deleted_at IS NULL
		  AND ($2::bigint IS NULL OR o.store_id = $2)
		  AND ($3::text = '' OR o.status::text = $3)
		  AND ($4::timestamptz IS NULL OR o.created_at >= $4)
		  AND ($5::timestamptz IS NULL OR o.created_at <= $5)`,
		vendorID, storeID, filter.Status, filter.From, filter.To,
	).Scan(&total)
	if err != nil {
		return nil, fmt.Errorf("count vendor transactions: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT o.public_id::text, o.order_number, s.public_id::text, s.name,
		       o.total_amount, o.commission_rate::float8, o.commission_amount, o.vendor_payout,
		       o.status::text, o.created_at
		FROM orders o
		JOIN stores s ON s.id = o.store_id
		WHERE s.vendor_id = $1 AND s.deleted_at IS NULL
		  AND ($2::bigint IS NULL OR o.store_id = $2)
		  AND ($3::text = '' OR o.status::text = $3)
		  AND ($4::timestamptz IS NULL OR o.created_at >= $4)
		  AND ($5::timestamptz IS NULL OR o.created_at <= $5)
		ORDER BY o.created_at DESC
		LIMIT $6 OFFSET $7`,
		vendorID, storeID, filter.Status, filter.From, filter.To, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list vendor transactions: %w", err)
	}
	defer rows.Close()

	items := make([]model.VendorTransaction, 0)
	for rows.Next() {
		var t model.VendorTransaction
		if err := rows.Scan(
			&t.OrderID, &t.OrderNumber, &t.StoreID, &t.StoreName,
			&t.GrossAmount, &t.CommissionRate, &t.CommissionAmount, &t.NetAmount,
			&t.Status, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan vendor transaction: %w", err)
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate vendor transactions: %w", err)
	}
	return &model.VendorTransactionPage{Transactions: items, TotalItems: total}, nil
}

func (r *vendorFinanceRepository) ListPlans(ctx context.Context, vendorUserID string) ([]model.SubscriptionPlan, *model.VendorSubscription, []model.VendorSubscription, error) {
	vendorID, _, _, err := r.resolveVendor(ctx, vendorUserID, "")
	if err != nil {
		return nil, nil, nil, err
	}

	planRows, err := r.pool.Query(ctx, `
		SELECT id, code, name_fa, monthly_price, commission_rate::float8, max_stores, max_active_offers, duration_days, is_active
		FROM subscription_plans
		WHERE is_active = true
		ORDER BY monthly_price ASC, id ASC`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list subscription plans: %w", err)
	}
	defer planRows.Close()

	plans := make([]model.SubscriptionPlan, 0)
	for planRows.Next() {
		var p model.SubscriptionPlan
		if err := planRows.Scan(&p.ID, &p.Code, &p.NameFa, &p.MonthlyPrice, &p.CommissionRate, &p.MaxStores, &p.MaxActiveOffers, &p.DurationDays, &p.IsActive); err != nil {
			return nil, nil, nil, fmt.Errorf("scan subscription plan: %w", err)
		}
		plans = append(plans, p)
	}
	if err := planRows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("iterate subscription plans: %w", err)
	}

	activeSub, err := loadActiveSubscription(ctx, r.pool, vendorID)
	if err != nil {
		return nil, nil, nil, err
	}

	histRows, err := r.pool.Query(ctx, `
		SELECT vs.public_id::text, vs.plan_id, sp.code, sp.name_fa, sp.commission_rate::float8,
		       vs.status::text, vs.price_paid, vs.starts_at, vs.ends_at, COALESCE(vs.review_note, ''), vs.created_at
		FROM vendor_subscriptions vs
		JOIN subscription_plans sp ON sp.id = vs.plan_id
		WHERE vs.vendor_id = $1
		ORDER BY vs.created_at DESC
		LIMIT 50`, vendorID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list subscription history: %w", err)
	}
	defer histRows.Close()

	history := make([]model.VendorSubscription, 0)
	for histRows.Next() {
		var s model.VendorSubscription
		if err := histRows.Scan(&s.ID, &s.PlanID, &s.PlanCode, &s.PlanNameFa, &s.CommissionRate,
			&s.Status, &s.PricePaid, &s.StartsAt, &s.EndsAt, &s.ReviewNote, &s.CreatedAt); err != nil {
			return nil, nil, nil, fmt.Errorf("scan subscription history: %w", err)
		}
		history = append(history, s)
	}
	if err := histRows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("iterate subscription history: %w", err)
	}

	return plans, activeSub, history, nil
}

func (r *vendorFinanceRepository) CreatePlanUpgradeRequest(ctx context.Context, vendorUserID string, planID int16, planCode string) (*model.VendorSubscription, error) {
	vendorID, _, _, err := r.resolveVendor(ctx, vendorUserID, "")
	if err != nil {
		return nil, err
	}

	var p model.SubscriptionPlan
	err = r.pool.QueryRow(ctx, `
		SELECT id, code, name_fa, monthly_price, commission_rate::float8
		FROM subscription_plans
		WHERE is_active = true
		  AND (($1::smallint > 0 AND id = $1) OR ($2::text <> '' AND code = $2))
		LIMIT 1`, planID, planCode,
	).Scan(&p.ID, &p.Code, &p.NameFa, &p.MonthlyPrice, &p.CommissionRate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrSubscriptionPlanNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find subscription plan: %w", err)
	}

	var sub model.VendorSubscription
	err = r.pool.QueryRow(ctx, `
		INSERT INTO vendor_subscriptions (vendor_id, plan_id, status, price_paid)
		VALUES ($1, $2, 'pending_review', $3)
		RETURNING public_id::text, plan_id, status::text, price_paid, starts_at, ends_at, COALESCE(review_note, ''), created_at`,
		vendorID, p.ID, p.MonthlyPrice,
	).Scan(&sub.ID, &sub.PlanID, &sub.Status, &sub.PricePaid, &sub.StartsAt, &sub.EndsAt, &sub.ReviewNote, &sub.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create plan upgrade request: %w", err)
	}
	sub.PlanCode = p.Code
	sub.PlanNameFa = p.NameFa
	sub.CommissionRate = p.CommissionRate
	return &sub, nil
}

func (r *vendorFinanceRepository) ListSettlements(ctx context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorSettlementPage, error) {
	vendorID, _, storeID, err := r.resolveVendor(ctx, vendorUserID, filter.StorePublicID)
	if err != nil {
		return nil, err
	}

	page, limit := normalizePageLimit(filter.Page, filter.Limit)
	offset := (page - 1) * limit

	var total int
	err = r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM payout_requests pr
		WHERE pr.vendor_id = $1
		  AND ($2::bigint IS NULL OR pr.store_id = $2)
		  AND ($3::text = '' OR pr.status::text = $3)
		  AND ($4::timestamptz IS NULL OR pr.created_at >= $4)
		  AND ($5::timestamptz IS NULL OR pr.created_at <= $5)`,
		vendorID, storeID, filter.Status, filter.From, filter.To,
	).Scan(&total)
	if err != nil {
		return nil, fmt.Errorf("count vendor settlements: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT pr.public_id::text, s.public_id::text, COALESCE(s.name, ''),
		       pr.amount, pr.status::text, COALESCE(pr.account_holder, ''), COALESCE(pr.iban, ''),
		       COALESCE(pr.bank_reference, ''), COALESCE(pr.rejection_reason, ''), pr.paid_at, pr.created_at
		FROM payout_requests pr
		LEFT JOIN stores s ON s.id = pr.store_id
		WHERE pr.vendor_id = $1
		  AND ($2::bigint IS NULL OR pr.store_id = $2)
		  AND ($3::text = '' OR pr.status::text = $3)
		  AND ($4::timestamptz IS NULL OR pr.created_at >= $4)
		  AND ($5::timestamptz IS NULL OR pr.created_at <= $5)
		ORDER BY pr.created_at DESC
		LIMIT $6 OFFSET $7`,
		vendorID, storeID, filter.Status, filter.From, filter.To, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list vendor settlements: %w", err)
	}
	defer rows.Close()

	items := make([]model.VendorPayoutRequest, 0)
	for rows.Next() {
		var p model.VendorPayoutRequest
		if err := rows.Scan(
			&p.ID, &p.StoreID, &p.StoreName,
			&p.Amount, &p.Status, &p.AccountHolder, &p.IBAN,
			&p.BankReference, &p.RejectionReason, &p.PaidAt, &p.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan vendor settlement: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate vendor settlements: %w", err)
	}
	return &model.VendorSettlementPage{Settlements: items, TotalItems: total}, nil
}

func (r *vendorFinanceRepository) CreatePayoutRequest(ctx context.Context, vendorUserID string, input model.CreatePayoutRequestInput) (*model.VendorPayoutRequest, error) {
	vendorID, userID, storeID, err := r.resolveVendor(ctx, vendorUserID, input.StorePublicID)
	if err != nil {
		return nil, err
	}

	var out *model.VendorPayoutRequest
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// Serialize concurrent payout requests for the same vendor to prevent double-withdrawal.
		var lockedVendorID int64
		if err := tx.QueryRow(ctx, `SELECT id FROM vendors WHERE id = $1 FOR UPDATE`, vendorID).Scan(&lockedVendorID); err != nil {
			return fmt.Errorf("lock vendor for payout: %w", err)
		}
		ov, err := r.loadOverview(ctx, tx, vendorID, storeID)
		if err != nil {
			return err
		}
		if input.Amount > ov.AvailableBalance {
			return repository.ErrInsufficientBalance
		}

		var p model.VendorPayoutRequest
		var storeName string
		if storeID != nil {
			_ = tx.QueryRow(ctx, `SELECT name FROM stores WHERE id = $1`, *storeID).Scan(&storeName)
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO payout_requests (vendor_id, store_id, amount, account_holder, iban, requested_by)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING public_id::text, amount, status::text, COALESCE(account_holder, ''), COALESCE(iban, ''),
			          COALESCE(bank_reference, ''), COALESCE(rejection_reason, ''), paid_at, created_at`,
			vendorID, storeID, input.Amount, input.AccountHolder, input.IBAN, userID,
		).Scan(&p.ID, &p.Amount, &p.Status, &p.AccountHolder, &p.IBAN,
			&p.BankReference, &p.RejectionReason, &p.PaidAt, &p.CreatedAt)
		if err != nil {
			return fmt.Errorf("insert payout request: %w", err)
		}
		if input.StorePublicID != "" {
			sid := input.StorePublicID
			p.StoreID = &sid
		}
		p.StoreName = storeName
		out = &p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func normalizePageLimit(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
}

var _ = time.Now
