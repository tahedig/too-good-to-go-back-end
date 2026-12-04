package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

var ibanRegex = regexp.MustCompile(`^IR[0-9]{24}$`)

type vendorFinanceService struct {
	repo repository.VendorFinanceRepository
}

// NewVendorFinanceService creates a VendorFinanceService.
func NewVendorFinanceService(repo repository.VendorFinanceRepository) serviceinterface.VendorFinanceService {
	return &vendorFinanceService{repo: repo}
}

func (s *vendorFinanceService) GetOverview(ctx context.Context, vendorUserID, storeID string) (*dto.VendorFinanceOverviewResponse, error) {
	ov, err := s.repo.GetOverview(ctx, vendorUserID, strings.TrimSpace(storeID))
	if err != nil {
		return nil, mapVendorFinanceErr(err)
	}
	res := &dto.VendorFinanceOverviewResponse{
		GrossRevenue:     ov.GrossRevenue,
		Commission:       ov.Commission,
		NetRevenue:       ov.NetRevenue,
		PaidAmount:       ov.PaidAmount,
		PendingPayout:    ov.PendingPayout,
		AvailableBalance: ov.AvailableBalance,
	}
	if ov.CurrentPlan != nil {
		p := toPlanDTO(*ov.CurrentPlan)
		res.CurrentPlan = &p
	}
	if ov.ActiveSub != nil {
		sub := toSubDTO(*ov.ActiveSub)
		res.ActiveSub = &sub
	}
	return res, nil
}

func (s *vendorFinanceService) ListTransactions(ctx context.Context, vendorUserID string, q serviceinterface.VendorFinanceQuery) (*dto.VendorFinanceTransactionsResponse, error) {
	page, limit := normalizeQueryPageLimit(q.Page, q.Limit)
	res, err := s.repo.ListTransactions(ctx, vendorUserID, model.VendorFinanceFilter{
		StorePublicID: strings.TrimSpace(q.StoreID),
		From:          q.From,
		To:            q.To,
		Status:        strings.TrimSpace(q.Status),
		Page:          page,
		Limit:         limit,
	})
	if err != nil {
		return nil, mapVendorFinanceErr(err)
	}
	items := make([]dto.VendorTransactionDTO, 0, len(res.Transactions))
	for _, t := range res.Transactions {
		items = append(items, dto.VendorTransactionDTO{
			OrderID:          t.OrderID,
			OrderNumber:      t.OrderNumber,
			StoreID:          t.StoreID,
			StoreName:        t.StoreName,
			GrossAmount:      t.GrossAmount,
			CommissionRate:   t.CommissionRate,
			CommissionAmount: t.CommissionAmount,
			NetAmount:        t.NetAmount,
			Status:           t.Status,
			CreatedAt:        t.CreatedAt,
		})
	}
	return &dto.VendorFinanceTransactionsResponse{
		Transactions: items,
		Pagination:   buildPaginationDTO(page, limit, res.TotalItems),
	}, nil
}

func (s *vendorFinanceService) ListPlans(ctx context.Context, vendorUserID string) (*dto.VendorFinancePlansResponse, error) {
	plans, active, history, err := s.repo.ListPlans(ctx, vendorUserID)
	if err != nil {
		return nil, mapVendorFinanceErr(err)
	}
	planDTOs := make([]dto.SubscriptionPlanDTO, 0, len(plans))
	for _, p := range plans {
		planDTOs = append(planDTOs, toPlanDTO(p))
	}
	histDTOs := make([]dto.VendorSubscriptionDTO, 0, len(history))
	for _, h := range history {
		histDTOs = append(histDTOs, toSubDTO(h))
	}
	var current *dto.VendorSubscriptionDTO
	if active != nil {
		c := toSubDTO(*active)
		current = &c
	}
	return &dto.VendorFinancePlansResponse{
		CurrentPlan:    current,
		Plans:          planDTOs,
		UpgradeHistory: histDTOs,
	}, nil
}

func (s *vendorFinanceService) RequestPlanUpgrade(ctx context.Context, vendorUserID string, req dto.PlanUpgradeRequest) (*dto.VendorSubscriptionDTO, error) {
	code := strings.TrimSpace(req.PlanCode)
	if req.PlanID <= 0 && code == "" {
		return nil, exception.NewBadRequest("plan_id or plan_code is required", []exception.FieldError{{
			Field: "plan_code", Message: "plan_id or plan_code is required",
		}})
	}
	sub, err := s.repo.CreatePlanUpgradeRequest(ctx, vendorUserID, req.PlanID, code)
	if err != nil {
		return nil, mapVendorFinanceErr(err)
	}
	out := toSubDTO(*sub)
	return &out, nil
}

func (s *vendorFinanceService) ListSettlements(ctx context.Context, vendorUserID string, q serviceinterface.VendorFinanceQuery) (*dto.VendorFinanceSettlementsResponse, error) {
	page, limit := normalizeQueryPageLimit(q.Page, q.Limit)
	res, err := s.repo.ListSettlements(ctx, vendorUserID, model.VendorFinanceFilter{
		StorePublicID: strings.TrimSpace(q.StoreID),
		From:          q.From,
		To:            q.To,
		Status:        strings.TrimSpace(q.Status),
		Page:          page,
		Limit:         limit,
	})
	if err != nil {
		return nil, mapVendorFinanceErr(err)
	}
	items := make([]dto.VendorSettlementDTO, 0, len(res.Settlements))
	for _, p := range res.Settlements {
		items = append(items, toSettlementDTO(p))
	}
	return &dto.VendorFinanceSettlementsResponse{
		Settlements: items,
		Pagination:  buildPaginationDTO(page, limit, res.TotalItems),
	}, nil
}

func (s *vendorFinanceService) RequestPayout(ctx context.Context, vendorUserID string, req dto.CreatePayoutRequest) (*dto.VendorSettlementDTO, error) {
	if req.Amount <= 0 {
		return nil, exception.NewBadRequest("invalid amount", []exception.FieldError{{
			Field: "amount", Message: "must be greater than 0",
		}})
	}
	holder := strings.TrimSpace(req.AccountHolder)
	if holder == "" {
		return nil, exception.NewBadRequest("invalid account_holder", []exception.FieldError{{
			Field: "account_holder", Message: "account_holder is required",
		}})
	}
	iban := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(req.IBAN), " ", ""))
	if !ibanRegex.MatchString(iban) {
		return nil, exception.NewBadRequest("invalid iban", []exception.FieldError{{
			Field: "iban", Message: "must be a valid IR IBAN (IR followed by 24 digits)",
		}})
	}

	p, err := s.repo.CreatePayoutRequest(ctx, vendorUserID, model.CreatePayoutRequestInput{
		StorePublicID: strings.TrimSpace(req.StoreID),
		Amount:        req.Amount,
		AccountHolder: holder,
		IBAN:          iban,
	})
	if err != nil {
		return nil, mapVendorFinanceErr(err)
	}
	out := toSettlementDTO(*p)
	return &out, nil
}

func normalizeQueryPageLimit(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
}

func buildPaginationDTO(page, limit, total int) dto.VendorPaginationDTO {
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	return dto.VendorPaginationDTO{
		Page:       page,
		Limit:      limit,
		TotalItems: total,
		TotalPages: totalPages,
	}
}

func toPlanDTO(p model.SubscriptionPlan) dto.SubscriptionPlanDTO {
	return dto.SubscriptionPlanDTO{
		ID:              p.ID,
		Code:            p.Code,
		NameFa:          p.NameFa,
		MonthlyPrice:    p.MonthlyPrice,
		CommissionRate:  p.CommissionRate,
		MaxStores:       p.MaxStores,
		MaxActiveOffers: p.MaxActiveOffers,
		DurationDays:    p.DurationDays,
	}
}

func toSubDTO(s model.VendorSubscription) dto.VendorSubscriptionDTO {
	return dto.VendorSubscriptionDTO{
		ID:             s.ID,
		PlanID:         s.PlanID,
		PlanCode:       s.PlanCode,
		PlanNameFa:     s.PlanNameFa,
		CommissionRate: s.CommissionRate,
		Status:         s.Status,
		PricePaid:      s.PricePaid,
		StartsAt:       s.StartsAt,
		EndsAt:         s.EndsAt,
		ReviewNote:     s.ReviewNote,
		CreatedAt:      s.CreatedAt,
	}
}

func toSettlementDTO(p model.VendorPayoutRequest) dto.VendorSettlementDTO {
	return dto.VendorSettlementDTO{
		ID:              p.ID,
		StoreID:         p.StoreID,
		StoreName:       p.StoreName,
		Amount:          p.Amount,
		Status:          p.Status,
		AccountHolder:   p.AccountHolder,
		IBAN:            p.IBAN,
		BankReference:   p.BankReference,
		RejectionReason: p.RejectionReason,
		PaidAt:          p.PaidAt,
		CreatedAt:       p.CreatedAt,
	}
}

func mapVendorFinanceErr(err error) error {
	switch {
	case errors.Is(err, repository.ErrVendorNotFound), errors.Is(err, repository.ErrStoreNotFound):
		return exception.NewNotFound("store or vendor not found")
	case errors.Is(err, repository.ErrSubscriptionPlanNotFound):
		return exception.NewNotFound("subscription plan not found")
	case errors.Is(err, repository.ErrInsufficientBalance):
		return exception.NewConflict("requested payout exceeds available balance")
	default:
		return exception.NewInternalServer(err)
	}
}
