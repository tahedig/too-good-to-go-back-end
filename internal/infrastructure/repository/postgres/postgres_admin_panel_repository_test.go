package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

func TestPostgresAdminSubscriptionStateAndConcurrentApprovals(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminPanelRepository(f.pool)

	wrongStateID := insertTestSubscription(t, f, f.vendorID, "rejected", 1)
	if _, err := repo.ReviewSubscription(ctx, wrongStateID, "active", "", f.audit("subscription.review", "vendor_subscription", wrongStateID)); !errors.Is(err, repository.ErrAdminPanelConflict) {
		t.Fatalf("rejected subscription should conflict, got %v", err)
	}

	existingActiveID := insertTestSubscription(t, f, f.vendorID, "active", 1)
	upgradeID := insertTestSubscription(t, f, f.vendorID, "pending_review", 1)
	if _, err := repo.ReviewSubscription(ctx, upgradeID, "active", "", f.audit("subscription.review", "vendor_subscription", upgradeID)); err != nil {
		t.Fatalf("approval should replace a pre-existing active subscription: %v", err)
	}
	var existingStatus string
	if err := f.pool.QueryRow(ctx, `SELECT status::text FROM vendor_subscriptions WHERE public_id=$1::uuid`, existingActiveID).Scan(&existingStatus); err != nil {
		t.Fatal(err)
	}
	if existingStatus != "expired" {
		t.Fatalf("pre-existing active subscription status=%s, want expired", existingStatus)
	}

	firstID := insertTestSubscription(t, f, f.vendorID, "pending_review", 1)
	secondID := insertTestSubscription(t, f, f.vendorID, "pending_review", 2)

	blocker, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(ctx)
	rows, err := blocker.Query(ctx, `SELECT id FROM vendor_subscriptions WHERE vendor_id=$1 ORDER BY id FOR UPDATE`, f.vendorID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	type result struct {
		id  string
		err error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for _, id := range []string{firstID, secondID} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, err := repo.ReviewSubscription(ctx, id, "active", "", f.audit("subscription.review", "vendor_subscription", id))
			results <- result{id: id, err: err}
		}(id)
	}
	waitForSubscriptionLockWaiters(t, f.pool, 2)
	if err := blocker.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	close(results)

	successes, conflicts := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			successes++
		case errors.Is(result.err, repository.ErrAdminPanelConflict):
			conflicts++
		default:
			t.Errorf("approval %s returned unexpected error: %v", result.id, result.err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("want one successful approval and one conflict, got successes=%d conflicts=%d", successes, conflicts)
	}
	var activeCount int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM vendor_subscriptions WHERE vendor_id=$1 AND status='active'`, f.vendorID).Scan(&activeCount); err != nil {
		t.Fatal(err)
	}
	if activeCount != 1 {
		t.Fatalf("expected exactly one active subscription, got %d", activeCount)
	}
}

func TestPostgresAdminSettlementStateAndConcurrentApproval(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminPanelRepository(f.pool)
	wrongStateID := insertTestPayout(t, f, "pending")
	if _, err := repo.ReviewSettlement(ctx, wrongStateID, "paid", "ref", "", f.audit("settlement.review", "payout_request", wrongStateID)); !errors.Is(err, repository.ErrAdminPanelConflict) {
		t.Fatalf("pending-to-paid should conflict, got %v", err)
	}

	payoutID := insertTestPayout(t, f, "pending")
	type result struct{ err error }
	results := make(chan result, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := repo.ReviewSettlement(ctx, payoutID, "approved", "", "", f.audit("settlement.review", "payout_request", payoutID))
			results <- result{err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successes, conflicts := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			successes++
		case errors.Is(result.err, repository.ErrAdminPanelConflict):
			conflicts++
		default:
			t.Errorf("settlement approval returned unexpected error: %v", result.err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("want one successful approval and one conflict, got successes=%d conflicts=%d", successes, conflicts)
	}
	if _, err := repo.ReviewSettlement(ctx, payoutID, "paid", "bank-ref", "", f.audit("settlement.review", "payout_request", payoutID)); err != nil {
		t.Fatalf("approved-to-paid should succeed: %v", err)
	}
	if _, err := repo.ReviewSettlement(ctx, payoutID, "approved", "", "", f.audit("settlement.review", "payout_request", payoutID)); !errors.Is(err, repository.ErrAdminPanelConflict) {
		t.Fatalf("paid-to-approved should conflict, got %v", err)
	}
}

func TestPostgresAdminFinanceWindowsAndTehranMidnight(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminPanelRepository(f.pool)
	tehran := time.FixedZone("Asia/Tehran", 3*60*60+30*60)
	today := time.Now().In(tehran)
	firstDay := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, tehran).AddDate(0, 0, -29)
	tomorrow := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, tehran).AddDate(0, 0, 1)

	f.order(f.customerID, f.storeID, "paid", 9000, firstDay.Add(-time.Microsecond))
	_, startID := f.order(f.customerID, f.storeID, "paid", 10000, firstDay)
	_, todayID := f.order(f.customerID, f.storeID, "no_show", 20000, today)
	f.order(f.customerID, f.storeID, "cancelled", 7000, today)
	f.order(f.customerID, f.storeID, "completed", 12000, tomorrow)
	for id, commission := range map[string]int64{startID: 1000, todayID: 3000} {
		if _, err := f.pool.Exec(ctx, `UPDATE orders SET commission_amount=$2,vendor_payout=total_amount-$2 WHERE public_id=$1::uuid`, id, commission); err != nil {
			t.Fatal(err)
		}
	}
	insertReportRefund(t, f, startID, 500, firstDay)
	insertReportRefund(t, f, todayID, 700, tomorrow)
	insertReportPayout(t, f, "paid", 300, firstDay)
	insertReportPayout(t, f, "pending", 400, tomorrow.Add(-time.Microsecond))
	insertReportPayout(t, f, "paid", 800, tomorrow)
	insertTestPayoutAt(t, f, "pending", 500, firstDay.AddDate(0, 0, -1))
	insertTestPayoutAt(t, f, "approved", 800, tomorrow.AddDate(0, 0, 1))
	insertTestSubscription(t, f, f.vendorID, "active", 1)

	overview, err := repo.GetFinanceOverview(ctx, "month")
	if err != nil {
		t.Fatal(err)
	}
	report, err := repo.GetFinanceReport(ctx, "month")
	if err != nil {
		t.Fatal(err)
	}
	if overview.GrossRevenue != 30000 || overview.PlatformCommission != 4000 ||
		overview.VendorPayouts != 26000 || overview.CompletedOrders != 2 {
		t.Fatalf("overview totals: %+v", overview)
	}
	if report.GrossSales != overview.GrossRevenue || report.PlatformCommission != overview.PlatformCommission {
		t.Fatalf("overview/report windows differ: overview=%+v report=%+v", overview, report)
	}
	if report.Refunds != 500 || report.PayoutsPaid != 300 || report.PayoutsPending != 400 {
		t.Fatalf("refund/payout reporting window: %+v", report)
	}
	if overview.PendingSettlements != 1700 || overview.PendingSettlementCount != 3 || overview.ActiveSubscriptions != 1 {
		t.Fatalf("period-independent overview fields: %+v", overview)
	}
	if len(report.DailyRevenue) != 30 {
		t.Fatalf("daily series has %d days, want 30", len(report.DailyRevenue))
	}
	var dailyGross, dailyCommission int64
	zeroSalesDays := 0
	for _, day := range report.DailyRevenue {
		dailyGross += day.GrossSales
		dailyCommission += day.Commission
		if day.GrossSales == 0 {
			zeroSalesDays++
		}
	}
	if dailyGross != report.GrossSales || dailyCommission != report.PlatformCommission || zeroSalesDays < 28 {
		t.Fatalf("daily series mismatch: gross=%d commission=%d zeroDays=%d report=%+v",
			dailyGross, dailyCommission, zeroSalesDays, report)
	}
	if !report.PeriodStart.Equal(firstDay) || !report.PeriodEnd.Equal(tomorrow) ||
		!overview.PeriodStart.Equal(firstDay) || !overview.PeriodEnd.Equal(tomorrow) {
		t.Fatalf("period bounds mismatch: report=[%s, %s) overview=[%s, %s) want=[%s, %s)",
			report.PeriodStart, report.PeriodEnd, overview.PeriodStart, overview.PeriodEnd, firstDay, tomorrow)
	}
	if report.DailyRevenue[0].Date != firstDay.Format("2006-01-02") ||
		report.DailyRevenue[len(report.DailyRevenue)-1].Date != today.Format("2006-01-02") {
		t.Fatalf("daily bounds: first=%s last=%s", report.DailyRevenue[0].Date, report.DailyRevenue[len(report.DailyRevenue)-1].Date)
	}
}

func TestPostgresAdminTransactionsFailedRetryCommission(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminPanelRepository(f.pool)
	now := time.Now().UTC()

	orderID, _ := f.order(f.customerID, f.storeID, "paid", 50000, now)
	if _, err := f.pool.Exec(ctx, `UPDATE orders SET commission_amount=5000, vendor_payout=45000 WHERE id=$1`, orderID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `
INSERT INTO payments (order_id, provider, authority, amount, status, created_at)
VALUES ($1, 'zarinpal', 'auth-fail', 50000, 'failed', $2)`, orderID, now.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `
INSERT INTO payments (order_id, provider, authority, provider_ref, amount, status, paid_at, created_at)
VALUES ($1, 'zarinpal', 'auth-ok', 'ref-ok', 50000, 'succeeded', $2, $2)`, orderID, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	items, total, err := repo.ListTransactions(ctx, "", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("expected 2 payment rows, got total=%d len=%d", total, len(items))
	}
	if items[0].ID == items[1].ID {
		t.Fatalf("expected unique transaction IDs, both were %q", items[0].ID)
	}

	var sawFailed, sawSucceeded bool
	for _, tx := range items {
		switch tx.Status {
		case "failed":
			sawFailed = true
			if tx.CommissionAmount != 0 || tx.VendorPayout != 0 {
				t.Fatalf("failed payment must have 0 commission and payout, got commission=%d payout=%d", tx.CommissionAmount, tx.VendorPayout)
			}
		case "succeeded":
			sawSucceeded = true
			if tx.CommissionAmount != 5000 || tx.VendorPayout != 45000 {
				t.Fatalf("succeeded payment commission/payout mismatch: commission=%d payout=%d", tx.CommissionAmount, tx.VendorPayout)
			}
		}
	}
	if !sawFailed || !sawSucceeded {
		t.Fatalf("expected both failed and succeeded payment rows, got %+v", items)
	}
}

func TestPostgresAdminSettingsUpdateRollsBackAtCommit(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminPanelRepository(f.pool)
	_, err := f.pool.Exec(ctx, `
CREATE FUNCTION fail_admin_setting_commit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.key='maintenance_mode' THEN
    RAISE EXCEPTION 'intentional deferred settings failure' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER fail_admin_setting_commit_trigger
AFTER UPDATE ON platform_settings DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION fail_admin_setting_commit()`)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]json.RawMessage{
		"support_phone":       json.RawMessage(`"+989121234567"`),
		"cancel_window_hours": json.RawMessage(`12`),
		"maintenance_mode":    json.RawMessage(`true`),
	}
	audit := f.audit("settings.update", "platform_settings", "platform")
	if _, err := repo.UpdateSettings(ctx, values, audit); err == nil {
		t.Fatal("expected deferred constraint to fail the transaction")
	}
	var phone, hours, maintenance string
	err = f.pool.QueryRow(ctx, `
SELECT
  (SELECT value#>>'{}' FROM platform_settings WHERE key='support_phone'),
  (SELECT value#>>'{}' FROM platform_settings WHERE key='cancel_window_hours'),
  (SELECT value#>>'{}' FROM platform_settings WHERE key='maintenance_mode')`).Scan(&phone, &hours, &maintenance)
	if err != nil {
		t.Fatal(err)
	}
	if phone != "+982100000000" || hours != "24" || maintenance != "false" {
		t.Fatalf("settings changed despite rollback: phone=%s hours=%s maintenance=%s", phone, hours, maintenance)
	}
	var auditCount int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM admin_activity_log WHERE request_id=$1`, audit.RequestID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 0 {
		t.Fatalf("failed settings transaction wrote %d audit rows", auditCount)
	}
}

func TestPostgresAdminAuditIdentityForMutations(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewAdminPanelRepository(f.pool)

	plan, err := repo.SavePlan(ctx, model.AdminPlan{
		Code: fmt.Sprintf("audit-plan-%d", f.uniqueSuffix()), NameFa: "طرح آزمایشی",
		MonthlyPrice: 1000, CommissionRate: 10, MaxStores: 1, MaxActiveOffers: 5, DurationDays: 30, IsActive: true,
	}, f.audit("plan.create", "subscription_plan", ""))
	if err != nil {
		t.Fatal(err)
	}
	price := int64(2000)
	if _, err := repo.UpdatePlan(ctx, plan.ID, model.AdminPlanUpdate{MonthlyPrice: &price},
		f.audit("plan.update", "subscription_plan", fmt.Sprint(plan.ID))); err != nil {
		t.Fatal(err)
	}
	rate := 12.5
	if _, err := repo.SetCommission(ctx, &rate, nil, f.audit("commission.update", "commission", "commission")); err != nil {
		t.Fatal(err)
	}

	subID := insertTestSubscription(t, f, f.vendorID, "pending_review", 1)
	if _, err := repo.ReviewSubscription(ctx, subID, "rejected", "not approved",
		f.audit("subscription.review", "vendor_subscription", subID)); err != nil {
		t.Fatal(err)
	}

	approvedID := insertTestPayout(t, f, "pending")
	if _, err := repo.ReviewSettlement(ctx, approvedID, "approved", "", "",
		f.audit("settlement.review", "payout_request", approvedID)); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReviewSettlement(ctx, approvedID, "paid", "bank-1", "",
		f.audit("settlement.review", "payout_request", approvedID)); err != nil {
		t.Fatal(err)
	}
	rejectedID := insertTestPayout(t, f, "pending")
	if _, err := repo.ReviewSettlement(ctx, rejectedID, "rejected", "", "invalid account",
		f.audit("settlement.review", "payout_request", rejectedID)); err != nil {
		t.Fatal(err)
	}

	var ticketID string
	if err := f.pool.QueryRow(ctx,
		`INSERT INTO support_tickets(user_id,subject,body) VALUES($1,'Help','Need help') RETURNING public_id::text`,
		f.customerID).Scan(&ticketID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateTicket(ctx, ticketID, "in_progress", "We are reviewing this.",
		f.audit("ticket.update", "support_ticket", ticketID)); err != nil {
		t.Fatal(err)
	}
	_, err = repo.UpdateSettings(ctx, map[string]json.RawMessage{"maintenance_mode": json.RawMessage(`true`)},
		f.audit("settings.update", "platform_settings", "platform"))
	if err != nil {
		t.Fatal(err)
	}

	rows, err := f.pool.Query(ctx, `
SELECT u.public_id::text,l.action,l.entity_type,l.entity_id,l.ip,l.user_agent,l.request_id
FROM admin_activity_log l JOIN users u ON u.id=l.admin_user_id
WHERE l.admin_user_id=$1 ORDER BY l.id`, f.adminID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var adminPublicID, action, entityType, entityID string
		var ip, userAgent, requestID *string
		if err := rows.Scan(&adminPublicID, &action, &entityType, &entityID, &ip, &userAgent, &requestID); err != nil {
			t.Fatal(err)
		}
		if adminPublicID != f.adminPublicID || ip == nil || *ip != "127.0.0.1" ||
			userAgent == nil || *userAgent != "admin-integration-test" || requestID == nil {
			t.Errorf("incorrect audit actor/metadata: admin=%s ip=%v ua=%v request=%v", adminPublicID, ip, userAgent, requestID)
		}
		if action == "" || entityType == "" || entityID == "" {
			t.Errorf("incomplete audit fields: action=%q entity=%q id=%q", action, entityType, entityID)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if count != 9 {
		t.Fatalf("expected nine audit rows (all successful mutations), got %d", count)
	}
}

func TestPostgresCommissionPrecedenceDuringCheckout(t *testing.T) {
	f := newAdminPGFixture(t)
	ctx := context.Background()
	repo := NewReservationRepository(f.pool)
	now := time.Now().UTC()
	if _, err := f.pool.Exec(ctx, `UPDATE vendors SET commission_rate=25 WHERE id=$1`, f.vendorID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE platform_settings SET value='10'::jsonb WHERE key='commission_default_percent'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO category_commission_overrides(category_id,commission_rate) VALUES(1,15)`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE subscription_plans SET commission_rate=20 WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `
INSERT INTO vendor_subscriptions(vendor_id,plan_id,status,starts_at,ends_at,reviewed_by,reviewed_at)
VALUES($1,2,'active',$2,$3,$4,$2)`, f.vendorID, now.Add(-time.Hour), now.Add(30*24*time.Hour), f.adminID); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		setup    func()
		wantRate float64
	}{
		{"vendor override", func() {}, 25},
		{"active subscription", func() {
			_, err := f.pool.Exec(ctx, `UPDATE vendors SET commission_rate=NULL WHERE id=$1`, f.vendorID)
			if err != nil {
				t.Fatal(err)
			}
		}, 20},
		{"category override", func() {
			_, err := f.pool.Exec(ctx, `UPDATE vendor_subscriptions SET status='expired' WHERE vendor_id=$1 AND status='active'`, f.vendorID)
			if err != nil {
				t.Fatal(err)
			}
		}, 15},
		{"platform default", func() {
			_, err := f.pool.Exec(ctx, `DELETE FROM category_commission_overrides WHERE category_id=1`)
			if err != nil {
				t.Fatal(err)
			}
		}, 10},
		{"fallback default", func() {
			_, err := f.pool.Exec(ctx, `DELETE FROM platform_settings WHERE key='commission_default_percent'`)
			if err != nil {
				t.Fatal(err)
			}
		}, 15},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			ownerID, customerPublicID := f.user("customer", fmt.Sprintf("Buyer %d", i+2))
			_ = ownerID
			result, err := repo.Create(ctx, repository.CreateReservationParams{
				UserPublicID: customerPublicID, OfferPublicID: f.offerPublicID, Quantity: 1,
			})
			if err != nil {
				t.Fatal(err)
			}
			var gotRate float64
			if err := f.pool.QueryRow(ctx, `SELECT commission_rate FROM orders WHERE public_id=$1::uuid`, result.Reservation.ID).Scan(&gotRate); err != nil {
				t.Fatal(err)
			}
			if gotRate != tc.wantRate {
				t.Errorf("commission rate=%v, want %v", gotRate, tc.wantRate)
			}
		})
	}
}

func insertTestSubscription(t *testing.T, f *adminPGFixture, vendorID int64, status string, planID int16) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(context.Background(), `
INSERT INTO vendor_subscriptions(vendor_id,plan_id,status,price_paid)
VALUES($1,$2,$3::subscription_status,1000) RETURNING public_id::text`, vendorID, planID, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertTestPayout(t *testing.T, f *adminPGFixture, status string) string {
	return insertTestPayoutAt(t, f, status, 1000, time.Now().UTC())
}

func insertTestPayoutAt(t *testing.T, f *adminPGFixture, status string, amount int64, createdAt time.Time) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(context.Background(), `
INSERT INTO payout_requests(vendor_id,store_id,amount,status,requested_by,created_at)
VALUES($1,$2,$3,$4::payout_status,$5,$6) RETURNING public_id::text`,
		f.vendorID, f.storeID, amount, status, f.customerID, createdAt).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertReportPayout(t *testing.T, f *adminPGFixture, status string, amount int64, createdAt time.Time) {
	t.Helper()
	insertTestPayoutAt(t, f, status, amount, createdAt)
}

func insertReportRefund(t *testing.T, f *adminPGFixture, orderPublicID string, amount int64, createdAt time.Time) {
	t.Helper()
	var paymentID, orderID int64
	if err := f.pool.QueryRow(context.Background(), `SELECT id FROM orders WHERE public_id=$1::uuid`, orderPublicID).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(context.Background(), `
INSERT INTO payments(order_id,provider,amount,status,authority,created_at)
VALUES($1,'integration-test',$2,'succeeded',$3,$4) RETURNING id`,
		orderID, amount, fmt.Sprintf("admin-test-payment-%d", f.uniqueSuffix()), createdAt).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(context.Background(), `
INSERT INTO refunds(payment_id,order_id,amount,reason,initiated_by,status,requested_by,created_at)
VALUES($1,$2,$3,'integration test','admin','succeeded',$4,$5)`, paymentID, orderID, amount, f.adminID, createdAt); err != nil {
		t.Fatal(err)
	}
}

func waitForSubscriptionLockWaiters(t *testing.T, pool *pgxpool.Pool, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var count int
		err := pool.QueryRow(context.Background(), `
SELECT count(*) FROM pg_stat_activity
WHERE wait_event_type='Lock' AND query ILIKE '%FROM vendor_subscriptions%'`).Scan(&count)
		if err == nil && count >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("subscription approvals did not reach the lock (wanted %d waiting statements)", want)
}
