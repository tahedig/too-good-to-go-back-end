package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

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
		"cancelled": true, "expired": true, "no_show": true, "active": true,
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
	if strings.TrimSpace(in.Status) == "inactive" {
		in.Status = "suspended"
	}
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
		if err != nil {
			fields = append(fields, exception.FieldError{Field: "page", Message: "شماره صفحه باید عدد صحیح باشد"})
			n = 1
		}
		page = n
	}
	if in.Limit != "" {
		n, err := strconv.Atoi(in.Limit)
		if err != nil {
			fields = append(fields, exception.FieldError{Field: "limit", Message: "اندازه صفحه باید عدد صحیح باشد"})
			n = adminGlobalDefaultLimit
		}
		limit = n
	}
	page, limit, pageFields := ParseAdminPagination(page, limit)
	fields = append(fields, pageFields...)
	status := strings.TrimSpace(in.Status)
	if _, ok := statuses["active"]; ok && status == "active" {
		status = "active"
	} else if status != "" && status != "active" && !statuses[status] {
		fields = append(fields, exception.FieldError{Field: "status", Message: "وضعیت فیلتر معتبر نیست"})
	}
	search, searchFields := NormalizeAdminSearch(in.Search)
	fields = append(fields, searchFields...)
	search = EscapeAdminSearch(search)

	storeID := strings.TrimSpace(in.StoreID)
	if storeID != "" && !security.IsID(storeID) {
		fields = append(fields, exception.FieldError{Field: "store_id", Message: "شناسه فروشگاه نامعتبر است"})
	}
	vendorID := strings.TrimSpace(in.VendorID)
	if vendorID != "" && !security.IsID(vendorID) {
		fields = append(fields, exception.FieldError{Field: "vendor_id", Message: "شناسه فروشنده نامعتبر است"})
	}
	date := strings.TrimSpace(in.Date)
	if date != "" {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			fields = append(fields, exception.FieldError{Field: "date", Message: "تاریخ باید با قالب YYYY-MM-DD باشد"})
		}
	}
	var categoryID int16
	if strings.TrimSpace(in.Category) != "" {
		n, err := strconv.ParseInt(strings.TrimSpace(in.Category), 10, 16)
		if err != nil || n < 1 {
			fields = append(fields, exception.FieldError{Field: "category", Message: "شناسه دسته‌بندی باید عدد مثبت باشد"})
		} else {
			categoryID = int16(n)
		}
	}
	if len(fields) > 0 {
		return repository.AdminGlobalListQuery{}, exception.NewBadRequest("invalid admin list query", fields)
	}
	return repository.AdminGlobalListQuery{
		Search:     search,
		Status:     status,
		Page:       page,
		Limit:      limit,
		StoreID:    storeID,
		VendorID:   vendorID,
		Date:       date,
		CategoryID: categoryID,
	}, nil
}
