package service

import (
	"context"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type slowCatalogueRepo struct {
	fakeCatalogueRepo
	delay time.Duration
}

func (s *slowCatalogueRepo) Categories(ctx context.Context) ([]model.CatalogueCategory, error) {
	time.Sleep(s.delay)
	return s.fakeCatalogueRepo.Categories(ctx)
}

func (s *slowCatalogueRepo) FilterData(ctx context.Context) (model.CatalogueFilterData, error) {
	time.Sleep(s.delay)
	return s.fakeCatalogueRepo.FilterData(ctx)
}

func BenchmarkPerfCatalogueCategories(b *testing.B) {
	svc := NewCatalogueService(&slowCatalogueRepo{delay: 2 * time.Millisecond})
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.HomeCategories(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPerfCatalogueFilters(b *testing.B) {
	svc := NewCatalogueService(&slowCatalogueRepo{delay: 2 * time.Millisecond})
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.Filters(ctx); err != nil {
			b.Fatal(err)
		}
	}
}
