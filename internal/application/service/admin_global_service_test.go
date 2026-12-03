package service

import (
	"context"
	"testing"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type adminGlobalRepositoryStub struct {
	query repository.AdminGlobalListQuery
}

func (s *adminGlobalRepositoryStub) ListOffers(_ context.Context, q repository.AdminGlobalListQuery) (*repository.AdminOfferPage, error) {
	s.query = q
	return &repository.AdminOfferPage{Items: []model.AdminOffer{}}, nil
}

func (s *adminGlobalRepositoryStub) ListOrders(_ context.Context, q repository.AdminGlobalListQuery) (*repository.AdminOrderPage, error) {
	s.query = q
	return &repository.AdminOrderPage{Items: []model.AdminGlobalOrder{}}, nil
}

func (s *adminGlobalRepositoryStub) ListCustomers(_ context.Context, q repository.AdminGlobalListQuery) (*repository.AdminCustomerPage, error) {
	s.query = q
	return &repository.AdminCustomerPage{Items: []model.AdminCustomer{}}, nil
}

func (s *adminGlobalRepositoryStub) GetOrder(context.Context, string) (*model.AdminOrderDetail, error) {
	return nil, repository.ErrAdminGlobalNotFound
}
func (s *adminGlobalRepositoryStub) GetCustomer(context.Context, string) (*model.AdminCustomerProfile, error) {
	return nil, repository.ErrAdminGlobalNotFound
}
func (s *adminGlobalRepositoryStub) ListCustomerOrders(context.Context, string, string, string, int, int) (*repository.AdminOrderPage, error) {
	return &repository.AdminOrderPage{Items: []model.AdminGlobalOrder{}}, nil
}

func TestAdminGlobalServiceListCustomersQuery(t *testing.T) {
	repo := &adminGlobalRepositoryStub{}
	svc := NewAdminGlobalService(repo)

	page, err := svc.ListCustomers(context.Background(), serviceinterface.AdminGlobalListInput{
		Search: "  Sara  ", Status: "active", Page: "2", Limit: "7",
	})
	if err != nil {
		t.Fatalf("ListCustomers: %v", err)
	}
	if repo.query.Search != "Sara" || repo.query.Status != "active" || repo.query.Page != 2 || repo.query.Limit != 7 {
		t.Fatalf("unexpected repository query: %+v", repo.query)
	}
	if len(page.Items) != 0 {
		t.Fatalf("expected empty items, got %d", len(page.Items))
	}
}

func TestAdminGlobalServiceRejectsInvalidPagination(t *testing.T) {
	repo := &adminGlobalRepositoryStub{}
	svc := NewAdminGlobalService(repo)
	if _, err := svc.ListOrders(context.Background(), serviceinterface.AdminGlobalListInput{Page: "0"}); err == nil {
		t.Fatal("expected invalid page error")
	}
	if repo.query.Page != 0 {
		t.Fatalf("repository called for invalid pagination: %+v", repo.query)
	}
}
