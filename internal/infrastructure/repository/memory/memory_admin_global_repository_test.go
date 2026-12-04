package memory

import (
	"context"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

func TestAdminGlobalRepositoryOffersPaginationAndSummary(t *testing.T) {
	repo := NewAdminGlobalRepository()
	now := time.Now()
	repo.AddOffer(model.AdminOffer{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "One", Status: "active", CreatedAt: now})
	repo.AddOffer(model.AdminOffer{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", Title: "Two", Status: "draft", CreatedAt: now.Add(-time.Minute)})

	page, err := repo.ListOffers(context.Background(), repository.AdminGlobalListQuery{Page: 2, Limit: 1})
	if err != nil {
		t.Fatalf("ListOffers: %v", err)
	}
	if page.Total != 2 || page.Summary.Total != 2 || page.Summary.Active != 1 || page.Summary.Draft != 1 {
		t.Fatalf("unexpected counts: %+v", page)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb" {
		t.Fatalf("unexpected page items: %+v", page.Items)
	}

	empty, err := repo.ListCustomers(context.Background(), repository.AdminGlobalListQuery{Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("ListCustomers: %v", err)
	}
	if empty.Items == nil {
		t.Fatal("expected a non-nil empty items slice")
	}
}
