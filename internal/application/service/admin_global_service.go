package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/pkg/security"
)

const (
	adminGlobalDefaultLimit = 20
	adminGlobalMaxLimit     = 100
)

type adminGlobalService struct {
	repo repository.AdminGlobalRepository
}

func NewAdminGlobalService(repo repository.AdminGlobalRepository) serviceinterface.AdminGlobalService {
	return &adminGlobalService{repo: repo}
}

func (s *adminGlobalService) ListOffers(ctx context.Context, in serviceinterface.AdminGlobalListInput) (*repository.AdminOfferPage, error) {
	q, err := normalizeAdminGlobalQuery(in, map[string]bool{
		"draft": true, "active": true, "inactive": true, "sold_out": true, "expired": true, "cancelled": true,
	})
	if err != nil {
		return nil, err
	}
	page, err := s.repo.ListOffers(ctx, q)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return page, nil
}

func (s *adminGlobalService) ListOrders(ctx context.Context, in serviceinterface.AdminGlobalListInput) (*repository.AdminOrderPage, error) {
	q, err := normalizeAdminGlobalQuery(in, map[string]bool{
		"pending_payment": true, "paid": true, "ready": true, "completed": true,
		"cancelled": true, "expired": true, "no_show": true,
	})
	if err != nil {
		return nil, err
	}
	page, err := s.repo.ListOrders(ctx, q)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return page, nil
}

func (s *adminGlobalService) ListCustomers(ctx context.Context, in serviceinterface.AdminGlobalListInput) (*repository.AdminCustomerPage, error) {
	q, err := normalizeAdminGlobalQuery(in, map[string]bool{"active": true, "suspended": true})
	if err != nil {
		return nil, err
	}
	page, err := s.repo.ListCustomers(ctx, q)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return page, nil
}

func (s *adminGlobalService) GetOrder(ctx context.Context, id string) (*model.AdminOrderDetail, error) {
	if !security.IsID(id) {
		return nil, exception.NewNotFound("سفارش یافت نشد")
	}
	item, err := s.repo.GetOrder(ctx, id)
	if errors.Is(err, repository.ErrAdminGlobalNotFound) {
		return nil, exception.NewNotFound("سفارش یافت نشد")
	}
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return item, nil
}

func (s *adminGlobalService) GetCustomer(ctx context.Context, id string) (*model.AdminCustomerProfile, error) {
	if !security.IsID(id) {
		return nil, exception.NewNotFound("مشتری یافت نشد")
	}
	item, err := s.repo.GetCustomer(ctx, id)
	if errors.Is(err, repository.ErrAdminGlobalNotFound) {
		return nil, exception.NewNotFound("مشتری یافت نشد")
	}
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return item, nil
}

func (s *adminGlobalService) ListCustomerOrders(ctx context.Context, id, search, status string, page, limit int) (*repository.AdminOrderPage, error) {
	if !security.IsID(id) {
		return nil, exception.NewNotFound("مشتری یافت نشد")
	}
	page, limit, fields := ParseAdminPagination(page, limit)
	if page > 1_000_000 {
		fields = append(fields, exception.FieldError{Field: "page", Message: "must not exceed 1000000"})
	}
	status = strings.TrimSpace(status)
	if status != "" {
		valid := map[string]bool{"pending_payment": true, "paid": true, "ready": true, "completed": true, "cancelled": true, "expired": true, "no_show": true, "active": true}
		if !valid[status] {
			fields = append(fields, exception.FieldError{Field: "status", Message: "must be a valid order status"})
		}
	}
	search, searchFields := NormalizeAdminSearch(search)
	fields = append(fields, searchFields...)
	if len(fields) > 0 {
		return nil, exception.NewBadRequest("invalid customer order query", fields)
	}
	result, err := s.repo.ListCustomerOrders(ctx, id, EscapeAdminSearch(search), status, page, limit)
	if errors.Is(err, repository.ErrAdminGlobalNotFound) {
		return nil, exception.NewNotFound("مشتری یافت نشد")
	}
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return result, nil
}

func normalizeAdminGlobalQuery(in serviceinterface.AdminGlobalListInput, statuses map[string]bool) (repository.AdminGlobalListQuery, error) {
	var fields []exception.FieldError
	page, limit := 1, adminGlobalDefaultLimit
	if in.Page != "" {
		n, err := strconv.Atoi(in.Page)
		if err != nil || n < 1 || n > int(^uint(0)>>1)/adminGlobalMaxLimit {
			fields = append(fields, exception.FieldError{Field: "page", Message: "must be at least 1"})
		} else {
			page = n
		}
	}
	if in.Limit != "" {
		n, err := strconv.Atoi(in.Limit)
		if err != nil || n < 1 || n > adminGlobalMaxLimit {
			fields = append(fields, exception.FieldError{Field: "limit", Message: "must be between 1 and 100"})
		} else {
			limit = n
		}
	}
	status := strings.TrimSpace(in.Status)
	if status != "" && !statuses[status] {
		fields = append(fields, exception.FieldError{Field: "status", Message: "must be a valid status"})
	}
	if len(fields) > 0 {
		return repository.AdminGlobalListQuery{}, exception.NewBadRequest("invalid admin list query", fields)
	}
	return repository.AdminGlobalListQuery{
		Search: strings.TrimSpace(in.Search),
		Status: status,
		Page:   page,
		Limit:  limit,
	}, nil
}
