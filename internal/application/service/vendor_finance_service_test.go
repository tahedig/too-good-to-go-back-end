package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type fakeVendorFinanceRepo struct {
	overviewVendorID string
	overviewStoreID  string
	overviewResult   *model.VendorFinanceOverview
	overviewErr      error

	txVendorID string
	txFilter   model.VendorFinanceFilter
	txResult   *model.VendorTransactionPage
	txErr      error

	plansVendorID string
	plans         []model.SubscriptionPlan
	activeSub     *model.VendorSubscription
	planHistory   []model.VendorSubscription
	plansErr      error

	upgradeVendorID string
	upgradePlanID   int16
	upgradePlanCode string
	upgradeResult   *model.VendorSubscription
	upgradeErr      error

	settlementsVendorID string
	settlementsFilter   model.VendorFinanceFilter
	settlementsResult   *model.VendorSettlementPage
	settlementsErr      error

	payoutVendorID string
	payoutInput    model.CreatePayoutRequestInput
	payoutResult   *model.VendorPayoutRequest
	payoutErr      error
}

func (f *fakeVendorFinanceRepo) GetOverview(_ context.Context, vendorUserID, storePublicID string) (*model.VendorFinanceOverview, error) {
	f.overviewVendorID = vendorUserID
	f.overviewStoreID = storePublicID
	return f.overviewResult, f.overviewErr
}

func (f *fakeVendorFinanceRepo) ListTransactions(_ context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorTransactionPage, error) {
	f.txVendorID = vendorUserID
	f.txFilter = filter
	return f.txResult, f.txErr
}

func (f *fakeVendorFinanceRepo) ListPlans(_ context.Context, vendorUserID string) ([]model.SubscriptionPlan, *model.VendorSubscription, []model.VendorSubscription, error) {
	f.plansVendorID = vendorUserID
	return f.plans, f.activeSub, f.planHistory, f.plansErr
}

func (f *fakeVendorFinanceRepo) CreatePlanUpgradeRequest(_ context.Context, vendorUserID string, planID int16, planCode string) (*model.VendorSubscription, error) {
	f.upgradeVendorID = vendorUserID
	f.upgradePlanID = planID
	f.upgradePlanCode = planCode
	return f.upgradeResult, f.upgradeErr
}

func (f *fakeVendorFinanceRepo) ListSettlements(_ context.Context, vendorUserID string, filter model.VendorFinanceFilter) (*model.VendorSettlementPage, error) {
	f.settlementsVendorID = vendorUserID
	f.settlementsFilter = filter
	return f.settlementsResult, f.settlementsErr
}

func (f *fakeVendorFinanceRepo) CreatePayoutRequest(_ context.Context, vendorUserID string, input model.CreatePayoutRequestInput) (*model.VendorPayoutRequest, error) {
	f.payoutVendorID = vendorUserID
	f.payoutInput = input
	return f.payoutResult, f.payoutErr
}

func TestVendorFinanceOverviewCalculations(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	end := now.Add(30 * 24 * time.Hour)

	t.Run("maps revenue, commission, balance, plan, and active subscription", func(t *testing.T) {
		repo := &fakeVendorFinanceRepo{
			overviewResult: &model.VendorFinanceOverview{
				GrossRevenue:     1000000,
				Commission:       150000,
				NetRevenue:       850000,
				PaidAmount:       500000,
				PendingPayout:    100000,
				AvailableBalance: 250000,
				CurrentPlan: &model.SubscriptionPlan{
					ID: 2, Code: "pro", NameFa: "حرفه‌ای", MonthlyPrice: 200000,
					CommissionRate: 0.15, MaxStores: 5, MaxActiveOffers: 50, DurationDays: 30,
				},
				ActiveSub: &model.VendorSubscription{
					ID: "sub-1", PlanID: 2, PlanCode: "pro", PlanNameFa: "حرفه‌ای",
					CommissionRate: 0.15, Status: "active", PricePaid: 200000,
					StartsAt: &now, EndsAt: &end, CreatedAt: now,
				},
			},
		}
		svc := NewVendorFinanceService(repo)

		got, err := svc.GetOverview(context.Background(), "vendor-1", "  store-9  ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.overviewVendorID != "vendor-1" || repo.overviewStoreID != "store-9" {
			t.Fatalf("unexpected scope args: vendor=%q store=%q", repo.overviewVendorID, repo.overviewStoreID)
		}
		if got.GrossRevenue != 1000000 || got.Commission != 150000 || got.NetRevenue != 850000 {
			t.Errorf("unexpected revenue summary: %+v", got)
		}
		if got.PaidAmount != 500000 || got.PendingPayout != 100000 || got.AvailableBalance != 250000 {
			t.Errorf("unexpected payout/balance summary: %+v", got)
		}
		if got.CurrentPlan == nil || got.CurrentPlan.Code != "pro" || got.CurrentPlan.CommissionRate != 0.15 {
			t.Errorf("unexpected current plan: %+v", got.CurrentPlan)
		}
		if got.ActiveSub == nil || got.ActiveSub.ID != "sub-1" || got.ActiveSub.Status != "active" {
			t.Errorf("unexpected active subscription: %+v", got.ActiveSub)
		}
	})

	t.Run("handles nil plan and subscription", func(t *testing.T) {
		repo := &fakeVendorFinanceRepo{overviewResult: &model.VendorFinanceOverview{}}
		svc := NewVendorFinanceService(repo)

		got, err := svc.GetOverview(context.Background(), "vendor-1", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.CurrentPlan != nil || got.ActiveSub != nil {
			t.Errorf("expected nil plan and subscription, got plan=%+v sub=%+v", got.CurrentPlan, got.ActiveSub)
		}
	})
}

func TestVendorFinanceTransactionsAndDateFiltering(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 19, 23, 59, 59, 0, time.UTC)

	repo := &fakeVendorFinanceRepo{
		txResult: &model.VendorTransactionPage{
			Transactions: []model.VendorTransaction{
				{
					OrderID:          "ord-1",
					OrderNumber:      "THDG-1001",
					StoreID:          "store-1",
					StoreName:        "نانوایی بهار",
					GrossAmount:      200000,
					CommissionRate:   0.15,
					CommissionAmount: 30000,
					NetAmount:        170000,
					Status:           "completed",
					CreatedAt:        from.Add(24 * time.Hour),
				},
			},
			TotalItems: 41,
		},
	}
	svc := NewVendorFinanceService(repo)

	resp, err := svc.ListTransactions(context.Background(), "vendor-1", serviceinterface.VendorFinanceQuery{
		StoreID: "  store-1  ",
		From:    &from,
		To:      &to,
		Status:  "  completed  ",
		Page:    0,
		Limit:   250,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.txVendorID != "vendor-1" || repo.txFilter.StorePublicID != "store-1" || repo.txFilter.Status != "completed" {
		t.Fatalf("unexpected tx scope/status: vendor=%q filter=%+v", repo.txVendorID, repo.txFilter)
	}
	if repo.txFilter.From == nil || !repo.txFilter.From.Equal(from) || repo.txFilter.To == nil || !repo.txFilter.To.Equal(to) {
		t.Fatalf("date filters not forwarded: from=%v to=%v", repo.txFilter.From, repo.txFilter.To)
	}
	if repo.txFilter.Page != 1 || repo.txFilter.Limit != 20 {
		t.Fatalf("expected clamped pagination (1, 20), got (%d, %d)", repo.txFilter.Page, repo.txFilter.Limit)
	}
	if len(resp.Transactions) != 1 || resp.Transactions[0].NetAmount != 170000 || resp.Transactions[0].CommissionAmount != 30000 {
		t.Fatalf("unexpected transaction DTO: %+v", resp.Transactions)
	}
	if resp.Pagination.TotalItems != 41 || resp.Pagination.TotalPages != 3 {
		t.Fatalf("unexpected pagination: %+v", resp.Pagination)
	}

	// Verify buildPaginationDTO edge cases: zero total and exact multiple.
	if p := buildPaginationDTO(1, 20, 0); p.TotalPages != 0 {
		t.Errorf("total=0: got total_pages=%d, want 0", p.TotalPages)
	}
	if p := buildPaginationDTO(1, 20, 40); p.TotalPages != 2 {
		t.Errorf("total=40: got total_pages=%d, want 2", p.TotalPages)
	}
}

func TestVendorFinancePlansSettlementsAndPayouts(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	from := now.Add(-7 * 24 * time.Hour)
	storeID := "store-1"

	t.Run("list plans and request plan upgrade", func(t *testing.T) {
		repo := &fakeVendorFinanceRepo{
			plans: []model.SubscriptionPlan{{ID: 1, Code: "free", NameFa: "رایگان"}},
			activeSub: &model.VendorSubscription{
				ID: "sub-active", PlanID: 1, PlanCode: "free", Status: "active", CreatedAt: now,
			},
			planHistory: []model.VendorSubscription{
				{ID: "sub-old", PlanID: 1, PlanCode: "free", Status: "expired", CreatedAt: from},
			},
			upgradeResult: &model.VendorSubscription{
				ID: "sub-new", PlanID: 2, PlanCode: "pro", Status: "pending", CreatedAt: now,
			},
		}
		svc := NewVendorFinanceService(repo)

		plansResp, err := svc.ListPlans(context.Background(), "vendor-1")
		if err != nil {
			t.Fatalf("ListPlans failed: %v", err)
		}
		if len(plansResp.Plans) != 1 || plansResp.CurrentPlan == nil || len(plansResp.UpgradeHistory) != 1 {
			t.Fatalf("unexpected plans response: %+v", plansResp)
		}

		// Missing both plan_id and plan_code -> 400.
		_, err = svc.RequestPlanUpgrade(context.Background(), "vendor-1", dto.PlanUpgradeRequest{})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Fatalf("empty upgrade req: want 400, got %v", err)
		}

		// Valid plan_code trimmed and forwarded.
		sub, err := svc.RequestPlanUpgrade(context.Background(), "vendor-1", dto.PlanUpgradeRequest{PlanCode: "  pro  "})
		if err != nil {
			t.Fatalf("RequestPlanUpgrade failed: %v", err)
		}
		if repo.upgradePlanCode != "pro" || sub.ID != "sub-new" {
			t.Fatalf("unexpected upgrade result: code=%q sub=%+v", repo.upgradePlanCode, sub)
		}

		// Unknown plan -> 404.
		repo.upgradeErr = repository.ErrSubscriptionPlanNotFound
		_, err = svc.RequestPlanUpgrade(context.Background(), "vendor-1", dto.PlanUpgradeRequest{PlanID: 99})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusNotFound {
			t.Fatalf("missing plan: want 404, got %v", err)
		}
	})

	t.Run("list settlements with date filtering", func(t *testing.T) {
		repo := &fakeVendorFinanceRepo{
			settlementsResult: &model.VendorSettlementPage{
				Settlements: []model.VendorPayoutRequest{{
					ID: "pay-1", StoreID: &storeID, StoreName: "نانوایی بهار",
					Amount: 300000, Status: "paid", AccountHolder: "علی رضایی",
					IBAN: "IR123456789012345678901234", CreatedAt: now,
				}},
				TotalItems: 1,
			},
		}
		svc := NewVendorFinanceService(repo)

		resp, err := svc.ListSettlements(context.Background(), "vendor-1", serviceinterface.VendorFinanceQuery{
			StoreID: "store-1", From: &from, To: &now, Status: "paid", Page: 1, Limit: 10,
		})
		if err != nil {
			t.Fatalf("ListSettlements failed: %v", err)
		}
		if repo.settlementsFilter.From == nil || !repo.settlementsFilter.From.Equal(from) || repo.settlementsFilter.To == nil || !repo.settlementsFilter.To.Equal(now) {
			t.Fatalf("settlement date filters not forwarded: %+v", repo.settlementsFilter)
		}
		if len(resp.Settlements) != 1 || resp.Settlements[0].Amount != 300000 {
			t.Fatalf("unexpected settlements response: %+v", resp)
		}
	})

	t.Run("payout request validation, IBAN normalization, and error mapping", func(t *testing.T) {
		repo := &fakeVendorFinanceRepo{
			payoutResult: &model.VendorPayoutRequest{
				ID: "pay-2", Amount: 200000, Status: "pending",
				AccountHolder: "مبینا هوشیار", IBAN: "IR123456789012345678901234", CreatedAt: now,
			},
		}
		svc := NewVendorFinanceService(repo)

		badRequests := []struct {
			name string
			req  dto.CreatePayoutRequest
		}{
			{"zero amount", dto.CreatePayoutRequest{Amount: 0, AccountHolder: "A", IBAN: "IR123456789012345678901234"}},
			{"negative amount", dto.CreatePayoutRequest{Amount: -10, AccountHolder: "A", IBAN: "IR123456789012345678901234"}},
			{"blank account holder", dto.CreatePayoutRequest{Amount: 1000, AccountHolder: "   ", IBAN: "IR123456789012345678901234"}},
			{"invalid iban", dto.CreatePayoutRequest{Amount: 1000, AccountHolder: "A", IBAN: "IR123"}},
		}
		for _, tc := range badRequests {
			_, err := svc.RequestPayout(context.Background(), "vendor-1", tc.req)
			if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
				t.Errorf("%s: want 400, got %v", tc.name, err)
			}
		}

		// Lowercase + spaced IR IBAN is normalized.
		p, err := svc.RequestPayout(context.Background(), "vendor-1", dto.CreatePayoutRequest{
			StoreID:       "  store-1  ",
			Amount:        200000,
			AccountHolder: "  مبینا هوشیار  ",
			IBAN:          " ir12 3456 7890 1234 5678 9012 34 ",
		})
		if err != nil {
			t.Fatalf("valid payout failed: %v", err)
		}
		if repo.payoutInput.IBAN != "IR123456789012345678901234" || repo.payoutInput.AccountHolder != "مبینا هوشیار" || repo.payoutInput.StorePublicID != "store-1" {
			t.Fatalf("payout input not normalized: %+v", repo.payoutInput)
		}
		if p.ID != "pay-2" {
			t.Fatalf("unexpected payout response: %+v", p)
		}

		for _, tc := range []struct {
			err  error
			want int
		}{
			{repository.ErrInsufficientBalance, http.StatusConflict},
			{repository.ErrVendorNotFound, http.StatusNotFound},
			{repository.ErrStoreNotFound, http.StatusNotFound},
			{errors.New("db error"), http.StatusInternalServerError},
		} {
			repo.payoutErr = tc.err
			_, err := svc.RequestPayout(context.Background(), "vendor-1", dto.CreatePayoutRequest{
				Amount: 200000, AccountHolder: "A", IBAN: "IR123456789012345678901234",
			})
			if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != tc.want {
				t.Errorf("err=%v: want %d, got %v", tc.err, tc.want, err)
			}
		}
	})
}
